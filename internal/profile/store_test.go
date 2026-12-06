package profile

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestStorePreservesConcurrentAdds(t *testing.T) {
	store := Store{dir: filepath.Join(t.TempDir(), "profiles with spaces")}
	profiles := []Profile{
		{Name: "dev35", Kind: AVD, SSH: "dev@home", Port: 5555},
		{Name: "phone", Kind: Phone, SSH: "home", Phone: "192.168.1.40", Port: 37171},
	}
	var writes sync.WaitGroup
	for _, p := range profiles {
		writes.Go(func() {
			if err := store.Add(p); err != nil {
				t.Error(err)
			}
		})
	}
	writes.Wait()
	for _, p := range profiles {
		if saved, err := store.Get(p.Name); err != nil || saved != p {
			t.Fatalf("profile %s: got %+v, %v; want %+v", p.Name, saved, err, p)
		}
	}
}

func TestPhoneUpdateRefusesStaleSnapshot(t *testing.T) {
	store := Store{dir: t.TempDir()}
	old := Profile{Name: "phone", Kind: Phone, SSH: "home", Phone: "192.168.1.40", Port: 37171}
	if err := store.Add(old); err != nil {
		t.Fatal(err)
	}
	next := old
	next.Port = 38943
	if err := store.Update(old, next); err != nil {
		t.Fatal(err)
	}
	stale := old
	stale.Port = 39000
	if err := store.Update(old, stale); err == nil {
		t.Fatal("a stale save changed the profile")
	}
	if saved, err := store.Get(old.Name); err != nil || saved != next {
		t.Fatalf("got %+v, %v; want %+v", saved, err, next)
	}
}

func TestConnectionLocksAreScopedToProfile(t *testing.T) {
	store := Store{dir: t.TempDir()}
	closeFirst, err := store.LockConnection("dev35")
	if err != nil {
		t.Fatal(err)
	}
	defer closeFirst()
	if unlock, err := store.LockConnection("dev35"); err == nil {
		unlock()
		t.Fatal("duplicate connection acquired the same lock")
	}
	unlock, err := store.LockConnection("phone")
	if err != nil {
		t.Fatalf("another profile must remain usable: %v", err)
	}
	defer unlock()
}
