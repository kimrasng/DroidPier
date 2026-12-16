package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

const storeVersion = 1

type Store struct {
	dir string
}

type document struct {
	Version  int                `json:"version"`
	Profiles map[string]Profile `json:"profiles"`
}

func Open() (Store, error) {
	dir, err := ConfigDir()
	if err != nil {
		return Store{}, err
	}
	return Store{dir: dir}, nil
}

// ConfigDir is the per-user directory for profiles and web console links.
func ConfigDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user configuration: %w", err)
	}
	return filepath.Join(dir, "remote-android"), nil
}

func (s Store) List() (map[string]Profile, error) {
	lock, err := s.writeLock()
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	doc, err := s.read()
	if err != nil {
		return nil, err
	}
	return doc.Profiles, nil
}

func (s Store) Remove(name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	return s.edit(func(doc document) error {
		if _, exists := doc.Profiles[name]; !exists {
			return fmt.Errorf("profile %q was not found", name)
		}
		delete(doc.Profiles, name)
		return nil
	})
}

// SyncManaged replaces all web-managed profiles with the given set. A manual
// profile with the same name as an assigned device is replaced and reported.
func (s Store) SyncManaged(profiles []Profile) (replaced []string, err error) {
	for _, p := range profiles {
		if !p.Managed {
			return nil, fmt.Errorf("profile %q is not web-managed", p.Name)
		}
		if err := p.Validate(); err != nil {
			return nil, err
		}
	}
	err = s.edit(func(doc document) error {
		for name, p := range doc.Profiles {
			if p.Managed {
				delete(doc.Profiles, name)
			}
		}
		for _, p := range profiles {
			if _, exists := doc.Profiles[p.Name]; exists {
				replaced = append(replaced, p.Name)
			}
			doc.Profiles[p.Name] = p
		}
		return nil
	})
	return replaced, err
}

func (s Store) Add(p Profile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	return s.edit(func(doc document) error {
		if _, exists := doc.Profiles[p.Name]; exists {
			return fmt.Errorf("profile %q already exists", p.Name)
		}
		doc.Profiles[p.Name] = p
		return nil
	})
}

func (s Store) Get(name string) (Profile, error) {
	if err := ValidateName(name); err != nil {
		return Profile{}, err
	}
	lock, err := s.writeLock()
	if err != nil {
		return Profile{}, err
	}
	defer lock.Close()
	doc, err := s.read()
	if err != nil {
		return Profile{}, err
	}
	p, exists := doc.Profiles[name]
	if !exists {
		return Profile{}, fmt.Errorf("profile %q was not found; use profile add first", name)
	}
	return p, nil
}

// Update writes a connected phone's new endpoint only if the profile still matches the one read.
func (s Store) Update(previous, next Profile) error {
	if err := next.Validate(); err != nil {
		return err
	}
	unchanged := next
	unchanged.Phone, unchanged.Port = previous.Phone, previous.Port
	if previous.Kind != Phone || unchanged != previous {
		return fmt.Errorf("only the saved phone address can be updated by connect")
	}
	return s.edit(func(doc document) error {
		if doc.Profiles[previous.Name] != previous {
			return fmt.Errorf("profile %q changed while it was connecting", previous.Name)
		}
		doc.Profiles[next.Name] = next
		return nil
	})
}

func (s Store) LockConnection(name string) (func() error, error) {
	if err := ValidateName(name); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(s.dir, "session-"+name+".lock"))
	locked, err := lock.TryLock()
	if err != nil {
		return nil, fmt.Errorf("lock profile connection: %w", err)
	}
	if !locked {
		return nil, fmt.Errorf("profile %q already has an active connection on this PC", name)
	}
	return lock.Close, nil
}

func (s Store) writeLock() (*flock.Flock, error) {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return nil, fmt.Errorf("create profile directory: %w", err)
	}
	lock := flock.New(filepath.Join(s.dir, "profiles.lock"))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	locked, err := lock.TryLockContext(ctx, 30*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("lock profiles: %w", err)
	}
	if !locked {
		return nil, fmt.Errorf("profile store is busy; try again")
	}
	return lock, nil
}

func (s Store) edit(update func(document) error) error {
	lock, err := s.writeLock()
	if err != nil {
		return err
	}
	defer lock.Close()
	doc, err := s.read()
	if err != nil {
		return err
	}
	if err := update(doc); err != nil {
		return err
	}
	if err := s.write(doc); err != nil {
		return fmt.Errorf("save profiles: %w", err)
	}
	return nil
}

func (s Store) read() (document, error) {
	path := filepath.Join(s.dir, "profiles.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return document{Version: storeVersion, Profiles: make(map[string]Profile)}, nil
	}
	if err != nil {
		return document{}, fmt.Errorf("read profiles: %w", err)
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return document{}, fmt.Errorf("decode %s: %w", path, err)
	}
	if doc.Version != storeVersion || doc.Profiles == nil {
		return document{}, fmt.Errorf("unsupported profile format in %s (version %d)", path, doc.Version)
	}
	for name, p := range doc.Profiles {
		p.Name = name
		if err := p.Validate(); err != nil {
			return document{}, fmt.Errorf("profile %q in %s: %w", name, path, err)
		}
		doc.Profiles[name] = p
	}
	return doc, nil
}

func (s Store) write(doc document) error {
	file, err := os.CreateTemp(s.dir, ".profiles-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return replaceFile(file.Name(), filepath.Join(s.dir, "profiles.json"))
}
