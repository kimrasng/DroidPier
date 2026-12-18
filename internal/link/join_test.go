package link

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"droidpier/internal/profile"
	"golang.org/x/crypto/ssh"
)

func TestAssignmentProfilesUseDedicatedKeyAndPinnedHost(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostKey, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Application Support")
	p := paths{dir: dir, key: filepath.Join(dir, "id_ed25519"), knownHosts: filepath.Join(dir, "known_hosts")}
	a := Assignment{
		User: "min",
		SSH:  SSH{User: "dohyun", Host: "100.64.0.10", Port: 2222, HostKeys: []string{strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hostKey))) + " comment"}},
		Devices: []Device{
			{Profile: "avd-dev35", Name: "dev35", Kind: "avd", Host: "127.0.0.1", Port: 5555, ConsoleToken: "console-token"},
			{Profile: "phone-pixel", Name: "pixel", Kind: "phone", Host: "192.0.2.4", Port: 37171},
		},
	}
	profiles, err := profilesFor(a, p)
	if err != nil {
		t.Fatal(err)
	}
	want := profile.Profile{Name: "avd-dev35", SSH: "dohyun@100.64.0.10", Kind: profile.AVD, Port: 5555,
		SSHPort: 2222, Identity: p.key, KnownHosts: p.knownHosts, Managed: true, Device: "dev35", ConsoleToken: "console-token"}
	if len(profiles) != 2 || profiles[0] != want || profiles[1].Phone != "192.0.2.4" {
		t.Fatalf("unexpected profiles: %+v", profiles)
	}
	hosts, err := knownHosts(a)
	if err != nil || string(hosts) != "[100.64.0.10]:2222 "+strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hostKey)))+"\n" {
		t.Fatalf("known_hosts: %q, %v", hosts, err)
	}
	a.Devices = append(a.Devices, Device{Profile: "avd-dev35", Kind: "avd", Port: 5557})
	if _, err := profilesFor(a, p); err == nil {
		t.Fatal("duplicate profile names must be rejected")
	}
}

func TestSSHKeyIsCreatedOnceWithPrivatePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "id_ed25519")
	first, err := sshKey(path)
	if err != nil || !strings.HasPrefix(first, "ssh-ed25519 ") {
		t.Fatalf("got %q, %v", first, err)
	}
	second, err := sshKey(path)
	if err != nil || second != first {
		t.Fatal("an existing key must be reused")
	}
	if info, err := os.Stat(path); err != nil || (info.Mode().Perm()&0077 != 0 && os.PathSeparator == '/') {
		t.Fatalf("private key permissions: %v %v", info.Mode(), err)
	}
}

func TestNormalizeURL(t *testing.T) {
	if got, err := NormalizeURL("http://100.64.0.10:8080/"); err != nil || got != "http://100.64.0.10:8080" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"ftp://host", "http://user@host", "http://host/path", "host:8080"} {
		if _, err := NormalizeURL(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
