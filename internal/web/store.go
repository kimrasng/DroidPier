package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.etcd.io/bbolt"
	"golang.org/x/crypto/bcrypt"
)

type account struct {
	Username    string
	DisplayName string
	Admin       bool
	Disabled    bool
	Password    []byte
	ADBKey      string
	Revision    uint64
	// Email receives password reset links. Accounts created before invites have none.
	Email string `json:",omitempty"`
}

type phone struct {
	IP    string
	Port  int
	Owner string
}

type job struct {
	Owner   string
	API     int
	Image   string
	Running bool
	Error   string
}

// laptop is a development PC linked with an install token. Secret is the
// SHA-256 of its API credential; SSHKey may only forward to assigned devices.
type laptop struct {
	Owner    string
	Name     string
	Secret   []byte
	SSHKey   string
	Created  time.Time
	LastSeen time.Time
}

// installToken is a single-use install command secret, stored as SHA-256.
type installToken struct {
	Owner   string
	Secret  []byte
	Expires time.Time
}

// invite is a single-use sign-up link. The invitee chooses the username and
// password; the role is fixed by the inviting administrator.
type invite struct {
	Secret    []byte
	Admin     bool
	Name      string
	Email     string
	CreatedBy string
	Created   time.Time
	Expires   time.Time
	UsedBy    string
	Used      time.Time
	Revoked   bool
}

// resetToken is a single-use password reset link, stored as SHA-256.
type resetToken struct {
	Owner   string
	Secret  []byte
	Expires time.Time
}

type catalog struct {
	Users     map[string]account
	Phones    map[string]phone
	AVDOwners map[string]string
	Jobs      map[string]job
	Laptops   map[string]laptop
	Installs  map[string]installToken
	Invites   map[string]invite
	Resets    map[string]resetToken
}

var (
	bucketKey = []byte("web")
	stateKey  = []byte("catalog-v1")
)

type store struct{ db *bbolt.DB }

func DefaultStateDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "remote-android", "web"), nil
}

func openStore(dir string) (store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return store{}, err
	}
	db, err := bbolt.Open(filepath.Join(dir, "catalog.db"), 0600, &bbolt.Options{Timeout: time.Second})
	if err != nil {
		return store{}, fmt.Errorf("웹 데이터베이스 열기: %w", err)
	}
	return store{db}, nil
}

func readCatalog(tx *bbolt.Tx) (catalog, error) {
	if bucket := tx.Bucket(bucketKey); bucket != nil {
		data := bucket.Get(stateKey)
		var c catalog
		if err := json.Unmarshal(data, &c); err != nil {
			return catalog{}, err
		}
		if c.Users == nil || c.Phones == nil || c.AVDOwners == nil || c.Jobs == nil {
			return catalog{}, errors.New("불완전한 웹 데이터베이스")
		}
		// Catalogs written before laptop linking have no laptop records.
		if c.Laptops == nil {
			c.Laptops = make(map[string]laptop)
		}
		if c.Installs == nil {
			c.Installs = make(map[string]installToken)
		}
		if c.Invites == nil {
			c.Invites = make(map[string]invite)
		}
		if c.Resets == nil {
			c.Resets = make(map[string]resetToken)
		}
		return c, nil
	}
	return catalog{
		Users:     make(map[string]account),
		Phones:    make(map[string]phone),
		AVDOwners: make(map[string]string),
		Jobs:      make(map[string]job),
		Laptops:   make(map[string]laptop),
		Installs:  make(map[string]installToken),
		Invites:   make(map[string]invite),
		Resets:    make(map[string]resetToken),
	}, nil
}

func (s store) view() (c catalog, err error) {
	err = s.db.View(func(tx *bbolt.Tx) error {
		c, err = readCatalog(tx)
		return err
	})
	return c, err
}

func (s store) edit(change func(*catalog) error) error {
	return s.db.Update(func(tx *bbolt.Tx) error {
		c, err := readCatalog(tx)
		if err != nil {
			return err
		}
		if err := change(&c); err != nil {
			return err
		}
		bucket, err := tx.CreateBucketIfNotExists(bucketKey)
		if err != nil {
			return err
		}
		data, err := json.Marshal(c)
		if err != nil {
			return err
		}
		return bucket.Put(stateKey, data)
	})
}

func passwordHash(password string) ([]byte, error) {
	// bcrypt accepts up to 72 bytes, including for multi-byte passwords.
	if n := len(password); n < 12 || n > 72 {
		return nil, errors.New("비밀번호는 12~72바이트여야 합니다.")
	}
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

const (
	setupTTL = 24 * time.Hour
	resetTTL = time.Hour
)

func inviteStatus(i invite, now time.Time) string {
	switch {
	case i.UsedBy != "":
		return "used"
	case i.Revoked:
		return "revoked"
	case !now.Before(i.Expires):
		return "expired"
	default:
		return "pending"
	}
}

// pruneLinks drops expired reset links and finished invites after a month.
func pruneLinks(c *catalog, now time.Time) {
	for id, i := range c.Invites {
		finished := i.Expires
		if i.Used.After(finished) {
			finished = i.Used
		}
		if inviteStatus(i, now) != "pending" && now.Sub(finished) > 30*24*time.Hour {
			delete(c.Invites, id)
		}
	}
	for id, t := range c.Resets {
		if !now.Before(t.Expires) {
			delete(c.Resets, id)
		}
	}
}

func addInvite(c *catalog, i invite, ttl time.Duration) (string, string) {
	now := time.Now()
	pruneLinks(c, now)
	id, token, hash := newSecret()
	i.Secret, i.Created, i.Expires = hash, now, now.Add(ttl)
	c.Invites[id] = i
	return id, token
}

// addReset replaces any earlier reset link of the same account.
func addReset(c *catalog, owner string, ttl time.Duration) (string, time.Time) {
	now := time.Now()
	pruneLinks(c, now)
	for id, t := range c.Resets {
		if t.Owner == owner {
			delete(c.Resets, id)
		}
	}
	id, token, hash := newSecret()
	expires := now.Add(ttl)
	c.Resets[id] = resetToken{Owner: owner, Secret: hash, Expires: expires}
	return token, expires
}

// SetupLink creates the one-time link with which the first administrator
// chooses a username and password. A new link replaces an unused one.
func SetupLink(dir, base, name string) (string, time.Time, error) {
	s, err := openStore(dir)
	if err != nil {
		return "", time.Time{}, err
	}
	defer s.db.Close()
	var token string
	var expires time.Time
	err = s.edit(func(c *catalog) error {
		if len(c.Users) != 0 {
			return errors.New("웹 관리자가 이미 설정되어 있습니다. 비밀번호를 잊었다면 reset-admin을 사용하세요.")
		}
		for id, i := range c.Invites {
			if i.CreatedBy == "" && inviteStatus(i, time.Now()) == "pending" {
				i.Revoked = true
				c.Invites[id] = i
			}
		}
		var id string
		id, token = addInvite(c, invite{Admin: true, Name: name}, setupTTL)
		expires = c.Invites[id].Expires
		return nil
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return base + "/invite/" + token, expires, nil
}

// ResetLink creates a one-time password reset link for an administrator.
func ResetLink(dir, base, username string) (string, time.Time, error) {
	s, err := openStore(dir)
	if err != nil {
		return "", time.Time{}, err
	}
	defer s.db.Close()
	var token string
	var expires time.Time
	err = s.edit(func(c *catalog) error {
		a, ok := c.Users[username]
		if !ok || !a.Admin {
			return errors.New("해당 관리자를 찾을 수 없습니다.")
		}
		token, expires = addReset(c, username, setupTTL)
		return nil
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return base + "/reset/" + token, expires, nil
}
