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

func TestSyncManagedKeepsManualProfiles(t *testing.T) {
	store := Store{dir: t.TempDir()}
	manual := Profile{Name: "home", Kind: AVD, SSH: "home", Port: 5555}
	clash := Profile{Name: "avd-dev35", Kind: AVD, SSH: "home", Port: 5555}
	for _, p := range []Profile{manual, clash} {
		if err := store.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	managed := Profile{Name: "avd-dev35", Kind: AVD, SSH: "dev@100.64.0.10", Port: 5555, SSHPort: 2222,
		Identity: filepath.Join(t.TempDir(), "id key"), KnownHosts: filepath.Join(t.TempDir(), "known hosts"), Managed: true}
	replaced, err := store.SyncManaged([]Profile{managed})
	if err != nil || len(replaced) != 1 || replaced[0] != "avd-dev35" {
		t.Fatalf("replaced %v, %v", replaced, err)
	}
	if saved, err := store.Get("avd-dev35"); err != nil || saved != managed {
		t.Fatalf("got %+v, %v", saved, err)
	}
	if _, err := store.SyncManaged(nil); err != nil {
		t.Fatal(err)
	}
	profiles, err := store.List()
	if err != nil || len(profiles) != 1 || profiles["home"] != manual {
		t.Fatalf("unlinking must only remove managed profiles: %+v, %v", profiles, err)
	}
	if _, err := store.SyncManaged([]Profile{{Name: "x", Kind: AVD, SSH: "h", Port: 1}}); err == nil {
		t.Fatal("an unmanaged profile must not be synced")
	}
}

func TestDeviceNameIsAlwaysValid(t *testing.T) {
	for _, device := range []string{"dev35", "Pixel_8 Pro", "a-very-long-device-name-that-exceeds-the-limit"} {
		name := DeviceName(Phone, device)
		if err := ValidateName(name); err != nil {
			t.Errorf("%s: %v", device, err)
		}
	}
	if got := DeviceName(AVD, "dev35"); got != "avd-dev35" {
		t.Fatalf("got %s", got)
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
