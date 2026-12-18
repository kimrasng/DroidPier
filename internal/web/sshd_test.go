package web

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"droidpier/internal/host"
	"golang.org/x/crypto/ssh"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// TestRestrictedSSHDForwardsOnlyAssignedPorts runs the generated
// configuration with the system's OpenSSH sshd as the current user.
func TestRestrictedSSHDForwardsOnlyAssignedPorts(t *testing.T) {
	sshd := "/usr/sbin/sshd"
	if _, err := os.Stat(sshd); err != nil || testing.Short() {
		t.Skip("OpenSSH sshd is not installed")
	}
	// StrictModes rejects group- or world-writable parents such as /tmp,
	// so use a private directory below the user's home like the real state dir.
	base, err := os.UserCacheDir()
	if err != nil {
		t.Skip(err)
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "droidpier-sshd-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	allowed, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer allowed.Close()
	go func() {
		for {
			conn, err := allowed.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "adb")
			conn.Close()
		}
	}()
	denied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Close()
	listen := "127.0.0.1:" + strconv.Itoa(freePort(t))
	path, config, _, err := writeSSHDConfig(t.Context(), dir, listen, sshd)
	if err != nil {
		t.Skipf("sshd rejected the configuration on this system: %v", err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	c := catalog{
		Users:     map[string]account{"min": {Username: "min"}},
		Phones:    map[string]phone{},
		AVDOwners: map[string]string{"dev35": "min"},
		Jobs:      map[string]job{},
		Laptops:   map[string]laptop{"A": {Owner: "min", SSHKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))}},
	}
	port := allowed.Addr().(*net.TCPAddr).Port
	if err := writePrivate(filepath.Join(sshdDir(dir), "authorized_keys"), authorizedKeys(c, []host.AVD{{Name: "dev35", ADBPort: port}})); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, path, "-D", "-e", "-f", config)
	var logs strings.Builder
	cmd.Stderr = &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
		if t.Failed() {
			t.Log(logs.String())
		}
	})
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	hostKey, err := os.ReadFile(filepath.Join(sshdDir(dir), "ssh_host_ed25519_key.pub"))
	if err != nil {
		t.Fatal(err)
	}
	pinned, _, _, _, err := ssh.ParseAuthorizedKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	username := os.Getenv("USER")
	var client *ssh.Client
	for range 50 {
		client, err = ssh.Dial("tcp", listen, &ssh.ClientConfig{
			User: username, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
			HostKeyCallback: ssh.FixedHostKey(pinned), Timeout: 2 * time.Second,
		})
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("connect to restricted sshd: %v", err)
	}
	defer client.Close()
	conn, err := client.Dial("tcp", allowed.Addr().String())
	if err != nil {
		t.Fatalf("forwarding to the assigned port failed: %v", err)
	}
	greeting, _ := io.ReadAll(conn)
	conn.Close()
	if string(greeting) != "adb" {
		t.Fatalf("forwarded connection returned %q", greeting)
	}
	if conn, err := client.Dial("tcp", denied.Addr().String()); err == nil {
		conn.Close()
		t.Fatal("forwarding to an unassigned port must be refused")
	}
	if session, err := client.NewSession(); err == nil {
		defer session.Close()
		if output, err := session.CombinedOutput("id"); err == nil {
			t.Fatalf("a restricted key must not run commands: %s", output)
		}
	}
}
