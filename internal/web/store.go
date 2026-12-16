package web

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"droidpier/internal/profile"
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
}

type phone struct {
	IP    string
	Port  int
	Owner string
}

type job struct {
	Owner   string
	API     int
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

type catalog struct {
	Users     map[string]account
	Phones    map[string]phone
	AVDOwners map[string]string
	Jobs      map[string]job
	Laptops   map[string]laptop
	Installs  map[string]installToken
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
		return c, nil
	}
	return catalog{
		Users:     make(map[string]account),
		Phones:    make(map[string]phone),
		AVDOwners: make(map[string]string),
		Jobs:      make(map[string]job),
		Laptops:   make(map[string]laptop),
		Installs:  make(map[string]installToken),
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

// AdminPassword sets an initial or replacement credential at the server console.
func AdminPassword(dir, username string, reset bool) (string, error) {
	if err := profile.ValidateName(username); err != nil {
		return "", err
	}
	s, err := openStore(dir)
	if err != nil {
		return "", err
	}
	defer s.db.Close()
	password := rand.Text()
	hash, err := passwordHash(password)
	if err != nil {
		return "", err
	}
	err = s.edit(func(c *catalog) error {
		if !reset {
			if len(c.Users) != 0 {
				return errors.New("웹 관리자가 이미 설정되어 있습니다.")
			}
			c.Users[username] = account{
				Username: username, DisplayName: username, Admin: true, Password: hash, Revision: 1,
			}
			return nil
		}
		a := c.Users[username]
		if !a.Admin {
			return errors.New("해당 관리자를 찾을 수 없습니다.")
		}
		a.Password = hash
		a.Revision++
		c.Users[username] = a
		return nil
	})
	if err != nil {
		return "", err
	}
	return password, nil
}
