package web

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"droidpier/internal/host"
	"droidpier/internal/link"
	"golang.org/x/crypto/ssh"
)

func testSSHKey(t *testing.T) string {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

func TestAuthorizedKeysOnlyPermitAssignedDevices(t *testing.T) {
	key, other, idle := testSSHKey(t), testSSHKey(t), testSSHKey(t)
	c := catalog{
		Users: map[string]account{
			"min": {Username: "min"}, "off": {Username: "off", Disabled: true}, "idle": {Username: "idle"},
		},
		Phones:    map[string]phone{"pixel": {IP: "192.0.2.4", Port: 37171, Owner: "min"}, "v6": {IP: "2001:db8::4", Port: 1, Owner: "min"}},
		AVDOwners: map[string]string{"dev35": "min", "old": "off"},
		Jobs:      map[string]job{},
		Laptops: map[string]laptop{
			"A": {Owner: "min", SSHKey: key}, "B": {Owner: "off", SSHKey: other}, "C": {Owner: "idle", SSHKey: idle},
		},
	}
	avds := []host.AVD{{Name: "dev35", ADBPort: 5555}, {Name: "old", ADBPort: 5557}, {Name: "free", ADBPort: 5559}}
	content := string(authorizedKeys(c, avds))
	want := `restrict,port-forwarding,permitopen="127.0.0.1:5555",permitopen="192.0.2.4:*",permitopen="[2001:db8::4]:*",command="/bin/false" ` + key + " droidpier:min:A\n"
	if !strings.Contains(content, want) {
		t.Fatalf("missing restricted key line:\n%s", content)
	}
	if strings.Contains(content, other) || strings.Contains(content, idle) || strings.Contains(content, "5557") || strings.Contains(content, "5559") {
		t.Fatalf("disabled users, users without devices or unassigned AVDs must not be granted:\n%s", content)
	}
	c.Phones["self"] = phone{IP: "127.0.0.1", Port: 40000, Owner: "min"}
	if content := string(authorizedKeys(c, avds)); strings.Contains(content, "127.0.0.1:*") || !strings.Contains(content, `permitopen="127.0.0.1:40000"`) {
		t.Fatalf("a phone address on the server itself must not get a wildcard port:\n%s", content)
	}
	delete(c.Phones, "self")
	before := grants([]byte(content))
	delete(c.AVDOwners, "dev35")
	after := grants(authorizedKeys(c, avds))
	if !revoked(before, after) || revoked(after, before) {
		t.Fatal("revocation must be detected only when a destination is removed")
	}
}

func linkedConsole(t *testing.T, f backend) (*server, string, string, *int) {
	t.Helper()
	dir := t.TempDir()
	password, err := AdminPassword(dir, "admin", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sshdDir(dir), 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"sshd.json":                `{"listen":"100.64.0.10:2222"}`,
		"ssh_host_ed25519_key.pub": testSSHKey(t) + "\n",
		"authorized_keys":          "",
	} {
		if err := os.WriteFile(filepath.Join(sshdDir(dir), name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.db.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	cfg := Config{SSHTarget: "test-server", StateDir: dir, PublicURL: "http://100.64.0.10:8080", ReleaseDir: filepath.Join(dir, "releases"),
		Listen: []string{"127.0.0.1:0", "100.64.0.10:8080"}}
	s, err := newServer(ctx, st, f, cfg, log.New(io.Discard, "", 0))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	restarts := new(int)
	s.restartSSHD = func(context.Context) error { *restarts++; return nil }
	h := httptest.NewServer(s.router())
	t.Cleanup(func() {
		cancel()
		h.Close()
		s.jobs.Wait()
	})
	return s, h.URL, password, restarts
}

func apiCall(t *testing.T, method, endpoint, credential string, body any, status int, result any) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, endpoint, payload)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != status {
		t.Fatalf("%s %s: got %d, want %d: %s", method, endpoint, resp.StatusCode, status, data)
	}
	if result != nil {
		if err := json.Unmarshal(data, result); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInstallTokenLinksLaptopAndFollowsAssignments(t *testing.T) {
	f := &fakeHost{avds: map[string]host.AVD{"dev35": {Name: "dev35", API: 35, ADBPort: 5555, Status: "active"}}}
	s, base, password, restarts := linkedConsole(t, f)
	admin, member := openBrowser(t, base), openBrowser(t, base)
	admin.login("admin", password)
	admin.post("/users/add", url.Values{"username": {"min"}, "password": {memberPassword}}, http.StatusSeeOther)
	admin.post("/devices/assign", url.Values{"kind": {"avd"}, "name": {"dev35"}, "owner": {"min"}}, http.StatusSeeOther)
	member.login("min", memberPassword)
	member.post("/account/install", url.Values{}, http.StatusSeeOther)
	page := member.dashboard()
	if page.Install == nil || !strings.HasPrefix(page.Install.Command, "curl -fsSL http://100.64.0.10:8080/install.sh | sh -s -- ") {
		t.Fatalf("install command missing: %+v", page.Install)
	}
	if again := member.dashboard(); again.Install != nil {
		t.Fatal("the install command must only be shown once")
	}
	token := page.Install.Command[strings.LastIndex(page.Install.Command, " ")+1:]
	if c, _ := s.store.view(); strings.Contains(string(mustJSON(t, c)), strings.SplitN(token, ".", 2)[1]) {
		t.Fatal("the install token secret must not be stored in plain text")
	}

	script := member.request("GET", "/install.sh", nil, http.StatusOK)
	if !strings.Contains(script, "base_url='http://100.64.0.10:8080'") || strings.Contains(script, token) {
		t.Fatal("install script must embed the public URL and no secrets")
	}

	sshKey := testSSHKey(t)
	adbKey := base64.StdEncoding.EncodeToString(make([]byte, 524)) + " laptop@test"
	join := link.JoinRequest{Token: token, Name: "min의 MacBook", SSHKey: sshKey, ADBKey: adbKey}
	var joined link.JoinResponse
	apiCall(t, "POST", base+"/api/join", "", join, http.StatusOK, &joined)
	if joined.SSH.Host != "100.64.0.10" || joined.SSH.Port != 2222 || len(joined.SSH.HostKeys) != 1 ||
		len(joined.Devices) != 1 || joined.Devices[0].Profile != "avd-dev35" || joined.Devices[0].Port != 5555 {
		t.Fatalf("unexpected assignment: %+v", joined)
	}
	apiCall(t, "POST", base+"/api/join", "", join, http.StatusUnauthorized, nil)

	keys, err := os.ReadFile(filepath.Join(sshdDir(s.StateDir), "authorized_keys"))
	if err != nil || !strings.Contains(string(keys), `permitopen="127.0.0.1:5555",command="/bin/false" `+sshKey) {
		t.Fatalf("authorized_keys was not restricted to the assigned AVD: %s %v", keys, err)
	}
	if c, _ := s.store.view(); c.Users["min"].ADBKey == "" {
		t.Fatal("join must register the laptop's ADB public key")
	}
	if page := member.dashboard(); len(page.Laptops) != 1 || page.Laptops[0].Name != "min의 MacBook" {
		t.Fatalf("linked laptop not listed: %+v", page.Laptops)
	}

	var current link.Assignment
	apiCall(t, "GET", base+"/api/devices", joined.Credential, nil, http.StatusOK, &current)
	if len(current.Devices) != 1 {
		t.Fatalf("assigned device missing: %+v", current)
	}
	apiCall(t, "GET", base+"/api/devices", joined.Credential+"x", nil, http.StatusUnauthorized, nil)

	admin.post("/devices/assign", url.Values{"kind": {"avd"}, "name": {"dev35"}, "owner": {""}}, http.StatusSeeOther)
	apiCall(t, "GET", base+"/api/devices", joined.Credential, nil, http.StatusOK, &current)
	keys, _ = os.ReadFile(filepath.Join(sshdDir(s.StateDir), "authorized_keys"))
	if len(current.Devices) != 0 || strings.Contains(string(keys), sshKey) || *restarts != 1 {
		t.Fatalf("unassignment must remove forwarding and restart sshd: devices=%v restarts=%d\n%s", current.Devices, *restarts, keys)
	}

	page = member.dashboard()
	member.post("/laptops/revoke", url.Values{"id": {page.Laptops[0].ID}}, http.StatusSeeOther)
	apiCall(t, "GET", base+"/api/devices", joined.Credential, nil, http.StatusUnauthorized, nil)
}

func TestExpiredInstallTokenAndHostCheck(t *testing.T) {
	s, base, password, _ := linkedConsole(t, &fakeHost{avds: map[string]host.AVD{}})
	admin := openBrowser(t, base)
	admin.login("admin", password)
	admin.post("/users/add", url.Values{"username": {"min"}, "password": {memberPassword}}, http.StatusSeeOther)
	admin.post("/users/install", url.Values{"username": {"min"}}, http.StatusSeeOther)
	page := admin.dashboard()
	if page.Install == nil || page.Install.Username != "min" {
		t.Fatal("admin must be able to issue an install command for a member")
	}
	token := page.Install.Command[strings.LastIndex(page.Install.Command, " ")+1:]
	if err := s.store.edit(func(c *catalog) error {
		for id, t := range c.Installs {
			t.Expires = time.Now().Add(-time.Second)
			c.Installs[id] = t
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	apiCall(t, "POST", base+"/api/join", "", link.JoinRequest{Token: token, SSHKey: testSSHKey(t)}, http.StatusUnauthorized, nil)

	for host, status := range map[string]int{"100.64.0.10:8080": http.StatusSeeOther, "evil.example:8080": http.StatusForbidden} {
		req, _ := http.NewRequest("GET", base+"/", nil)
		req.Host = host
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("Host %s: got %d, want %d", host, resp.StatusCode, status)
		}
	}
}

func TestListenAndPublicURLValidation(t *testing.T) {
	for address, ok := range map[string]bool{
		"127.0.0.1:8080": true, "[::1]:8080": true, "100.71.97.35:8080": true, "[fd7a:115c:a1e0::1]:8080": true,
		"0.0.0.0:8080": false, "192.168.1.10:8080": false, "203.0.113.5:8080": false,
	} {
		if _, err := checkListen(address, "--listen"); (err == nil) != ok {
			t.Errorf("%s: got %v", address, err)
		}
	}
	if got, err := checkPublicURL("http://100.71.97.35:8080/"); err != nil || got != "http://100.71.97.35:8080" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := checkPublicURL("http://100.71.97.35:8080/path?x=1"); err == nil {
		t.Fatal("a public URL with a path must be rejected")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
