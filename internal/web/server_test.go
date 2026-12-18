package web

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"droidpier/internal/host"
)

const memberPassword = "initial-member-password"

type creation struct {
	name  string
	api   int
	image string
	key   string
}

type fakeHost struct {
	mu      sync.Mutex
	avds    map[string]host.AVD
	create  chan creation
	proceed chan error
}

func (f *fakeHost) List(context.Context) ([]host.AVD, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var result []host.AVD
	for _, avd := range f.avds {
		result = append(result, avd)
	}
	return result, nil
}

func (f *fakeHost) Create(ctx context.Context, name string, api int, image string, key []byte) (host.AVD, error) {
	f.create <- creation{name, api, image, string(key)}
	select {
	case <-ctx.Done():
		return host.AVD{}, ctx.Err()
	case err := <-f.proceed:
		if err != nil {
			return host.AVD{}, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	token, _ := host.PublicKeyToken(key)
	avd := host.AVD{Name: name, API: api, Image: image, ADBPort: 5557, Status: "inactive", Key: token}
	f.avds[name] = avd
	return avd, nil
}

func (f *fakeHost) Rekey(_ context.Context, name string, key []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	avd, ok := f.avds[name]
	if !ok {
		return errors.New("AVD does not exist")
	}
	avd.Key, _ = host.PublicKeyToken(key)
	f.avds[name] = avd
	return nil
}

func (f *fakeHost) ConsoleToken(_ context.Context, name string) (string, error) {
	return "console-" + name, nil
}

func (f *fakeHost) SetRunning(_ context.Context, name string, running bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	avd, ok := f.avds[name]
	if !ok {
		return errors.New("AVD does not exist")
	}
	avd.Status = "inactive"
	if running {
		avd.Status = "active"
	}
	f.avds[name] = avd
	return nil
}

type browser struct {
	t      *testing.T
	client *http.Client
	base   string
	csrf   string
}

var pageData = regexp.MustCompile(`data-view="([^"]+)"`)

func openBrowser(t *testing.T, base string) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &browser{t: t, client: client, base: base}
}

func (b *browser) request(method, path string, form url.Values, status int) string {
	b.t.Helper()
	req, err := http.NewRequest(method, b.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		b.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := b.client.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != status {
		b.t.Fatalf("%s %s: got %d with error %v, want %d; %s", method, path, resp.StatusCode, err, status, body)
	}
	return string(body)
}

func (b *browser) login(username, password string) {
	b.t.Helper()
	b.request("POST", "/login", url.Values{"username": {username}, "password": {password}}, http.StatusSeeOther)
	b.csrf = b.dashboard().CSRF
	if b.csrf == "" {
		b.t.Fatal("dashboard is missing the session CSRF token")
	}
}

func (b *browser) dashboard() pageView {
	b.t.Helper()
	body := b.request("GET", "/", nil, http.StatusOK)
	match := pageData.FindStringSubmatch(body)
	if len(match) != 2 {
		b.t.Fatal("dashboard is missing its frontend data")
	}
	var page pageView
	if err := json.Unmarshal([]byte(html.UnescapeString(match[1])), &page); err != nil {
		b.t.Fatalf("decode dashboard data: %v", err)
	}
	return page
}

func (b *browser) post(path string, form url.Values, status int) {
	b.t.Helper()
	form.Set("csrf", b.csrf)
	b.request("POST", path, form, status)
}

// seedAdmin stores an administrator the way the password-printing init-admin
// of earlier releases did, so every test also covers those accounts.
func seedAdmin(t *testing.T, dir string) string {
	t.Helper()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.db.Close()
	password := rand.Text()
	hash, err := passwordHash(password)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.edit(func(c *catalog) error {
		c.Users["admin"] = account{Username: "admin", DisplayName: "admin", Admin: true, Password: hash, Revision: 1}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return password
}

// tokenCSRF opens a link page and returns its form token.
func (b *browser) tokenCSRF(path string) string {
	b.t.Helper()
	body := b.request("GET", path, nil, http.StatusOK)
	match := pageData.FindStringSubmatch(body)
	var view tokenView
	if len(match) != 2 || json.Unmarshal([]byte(html.UnescapeString(match[1])), &view) != nil || view.CSRF == "" {
		b.t.Fatalf("%s did not render a usable form", path)
	}
	return view.CSRF
}

// invite creates an invite through the admin's console and returns its path.
func (b *browser) invite(form url.Values) string {
	b.t.Helper()
	if form.Get("ttl") == "" {
		form.Set("ttl", "72h")
	}
	if form.Get("role") == "" {
		form.Set("role", "member")
	}
	b.post("/invites/create", form, http.StatusSeeOther)
	link := b.dashboard().Link
	if link == nil {
		b.t.Fatal("invite link missing")
	}
	u, err := url.Parse(link.URL)
	if err != nil || !strings.HasPrefix(u.Path, "/invite/") {
		b.t.Fatalf("invalid invite link %q", link.URL)
	}
	return u.Path
}

// addMember invites a member and signs up in a separate browser.
func (b *browser) addMember(username, displayName, adbKey string) *browser {
	b.t.Helper()
	path := b.invite(url.Values{"name": {displayName}})
	guest := openBrowser(b.t, b.base)
	csrf := guest.tokenCSRF(path)
	guest.request("POST", path, url.Values{"csrf": {csrf}, "username": {username}, "display_name": {displayName},
		"password": {memberPassword}, "password_confirm": {memberPassword}, "adb_key": {adbKey}}, http.StatusSeeOther)
	return guest
}

func testConsole(t *testing.T, f backend) (*server, string, string) {
	t.Helper()
	dir := t.TempDir()
	password := seedAdmin(t, dir)
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.db.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	s, err := newServer(ctx, st, f, Config{SSHTarget: "test-server", StateDir: dir}, log.New(io.Discard, "", 0))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	h := httptest.NewServer(s.router())
	t.Cleanup(func() {
		cancel()
		h.Close()
		s.jobs.Wait()
	})
	return s, h.URL, password
}

func TestDashboardPermissionsAndAssignment(t *testing.T) {
	f := &fakeHost{avds: map[string]host.AVD{}}
	s, base, password := testConsole(t, f)
	admin, member := openBrowser(t, base), openBrowser(t, base)
	member.request("GET", "/", nil, http.StatusSeeOther)
	admin.login("admin", password)
	admin.request("POST", "/invites/create", url.Values{"role": {"admin"}, "ttl": {"72h"}}, http.StatusForbidden)
	displayName := `민 "Droid" <이름>`
	admin.addMember("min", displayName, "")
	for i, device := range []string{"test-pixel", "other-phone"} {
		ports := []string{"37171", "38171"}
		admin.post("/devices/phone", url.Values{
			"mode": {"create"}, "name": {device}, "ip": {"192.0.2.2"}, "port": {ports[i]},
		}, http.StatusSeeOther)
	}
	admin.post("/devices/assign", url.Values{"kind": {"phone"}, "name": {"test-pixel"}, "owner": {"min"}}, http.StatusSeeOther)
	member.login("min", memberPassword)
	page := member.dashboard()
	if page.Viewer.Admin || page.Viewer.DisplayName != displayName || len(page.Users) != 0 ||
		len(page.Devices) != 1 || page.Devices[0].Name != "test-pixel" || page.Devices[0].CanAssign ||
		!strings.Contains(strings.Join(page.Devices[0].Commands, "\n"), "--phone 192.0.2.2 --port 37171") {
		t.Fatal("member must only see their assigned device and connection details")
	}
	member.post("/devices/assign", url.Values{"kind": {"phone"}, "name": {"other-phone"}, "owner": {"min"}}, http.StatusForbidden)
	admin.post("/devices/phone", url.Values{
		"mode": {"update"}, "name": {"test-pixel"}, "ip": {"192.0.2.3"}, "port": {"39999"},
	}, http.StatusSeeOther)
	page = member.dashboard()
	if len(page.Devices) != 1 || !strings.Contains(strings.Join(page.Devices[0].Commands, "\n"), "--phone 192.0.2.3 --port 39999") {
		t.Fatal("editing a phone must preserve assignment")
	}
	req, err := http.NewRequest("POST", base+"/devices/assign", strings.NewReader(url.Values{
		"csrf": {admin.csrf}, "kind": {"phone"}, "name": {"test-pixel"},
	}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://foreign.invalid")
	resp, err := admin.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin mutation was not blocked: %d", resp.StatusCode)
	}
	admin.post("/users/state", url.Values{"username": {"min"}, "action": {"disable"}}, http.StatusSeeOther)
	member.request("GET", "/", nil, http.StatusSeeOther)
	member.request("POST", "/login", url.Values{"username": {"min"}, "password": {memberPassword}}, http.StatusUnauthorized)
	c, err := s.store.view()
	if err != nil || c.Phones["test-pixel"].Owner != "min" || !c.Users["min"].Disabled {
		t.Fatalf("cross-origin request or disabling changed the saved assignment: %v", err)
	}
}

func TestAVDCreationAndLifecycle(t *testing.T) {
	f := &fakeHost{
		avds:    map[string]host.AVD{"cli-avd": {Name: "cli-avd", API: 35, ADBPort: 5555, Status: "active"}},
		create:  make(chan creation, 1),
		proceed: make(chan error, 1),
	}
	s, base, password := testConsole(t, f)
	admin := openBrowser(t, base)
	admin.login("admin", password)
	if page := admin.request("GET", "/", nil, http.StatusOK); !strings.Contains(page, "cli-avd") {
		t.Fatal("an AVD from the existing CLI registry was not displayed")
	}
	admin.post("/avds/create", url.Values{"name": {"dev35"}, "api": {"35"}, "owner": {"admin"}}, http.StatusBadRequest)
	key := base64.StdEncoding.EncodeToString(make([]byte, 524))
	admin.post("/account/key", url.Values{"adb_key": {key}}, http.StatusSeeOther)
	admin.post("/avds/create", url.Values{"name": {"dev35"}, "api": {"35"}, "owner": {"admin"}, "image": {"default"}}, http.StatusBadRequest)
	createForm := url.Values{"name": {"dev35"}, "api": {"35"}, "owner": {"admin"}, "image": {"google_apis_playstore"}}
	admin.post("/avds/create", createForm, http.StatusSeeOther)
	select {
	case got := <-f.create:
		if got != (creation{"dev35", 35, "google_apis_playstore", key + "\n"}) {
			t.Fatal("the host did not receive the assignee's registered public key or requested AVD configuration")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("background AVD creation did not start")
	}
	if page := admin.request("GET", "/", nil, http.StatusOK); !strings.Contains(page, "생성 중") || strings.Contains(page, key) {
		t.Fatal("dashboard must report running work without rendering public key contents")
	}
	admin.post("/avds/create", createForm, http.StatusBadRequest)
	f.proceed <- errors.New("SDK install failed")
	s.jobs.Wait()
	if page := admin.request("GET", "/", nil, http.StatusOK); !strings.Contains(page, "SDK install failed") {
		t.Fatal("failed creation was not reported")
	}
	admin.post("/avds/create", createForm, http.StatusSeeOther)
	select {
	case <-f.create:
	case <-time.After(5 * time.Second):
		t.Fatal("failed creation could not be retried")
	}
	f.proceed <- nil
	s.jobs.Wait()
	admin.post("/avds/state", url.Values{"name": {"dev35"}, "action": {"start"}}, http.StatusSeeOther)
	page := admin.request("GET", "/", nil, http.StatusOK)
	if !strings.Contains(page, "remote-android profile add avd-dev35 --ssh test-server --avd-port 5557") {
		t.Fatal("newly created AVD did not retain its owner or connection instructions")
	}
	admin.post("/avds/state", url.Values{"name": {"dev35"}, "action": {"stop"}}, http.StatusSeeOther)
	if page := admin.request("GET", "/", nil, http.StatusOK); !strings.Contains(page, "중지됨") {
		t.Fatal("AVD stop was not shown in the dashboard")
	}
}

func TestRestartPreservesCatalogAndMarksInterruptedCreation(t *testing.T) {
	dir := t.TempDir()
	seedAdmin(t, dir)
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.edit(func(c *catalog) error {
		c.Phones["pixel"] = phone{IP: "192.0.2.2", Port: 37171, Owner: "admin"}
		c.Jobs["dev35"] = job{Owner: "admin", API: 35, Running: true}
		return nil
	}); err != nil {
		st.db.Close()
		t.Fatal(err)
	}
	if err := st.db.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.db.Close()
	if _, err := newServer(t.Context(), st, &fakeHost{}, Config{SSHTarget: "test-server", StateDir: dir}, log.New(io.Discard, "", 0)); err != nil {
		t.Fatal(err)
	}
	c, err := st.view()
	if err != nil || c.Phones["pixel"].Owner != "admin" || c.Jobs["dev35"].Running ||
		c.Jobs["dev35"].Error == "" || c.AVDOwners["dev35"] != "" {
		t.Fatalf("restart lost an assignment or accepted incomplete creation: %v", err)
	}
}

func TestReassignedAVDWarnsUntilRekeyed(t *testing.T) {
	first := base64.StdEncoding.EncodeToString(make([]byte, 524))
	f := &fakeHost{avds: map[string]host.AVD{
		"play": {Name: "play", API: 35, Image: "google_apis_playstore", ADBPort: 5555, Status: "active", Key: first},
		"apis": {Name: "apis", API: 35, Image: "google_apis", ADBPort: 5557, Status: "active", Key: first},
	}}
	_, base, password := testConsole(t, f)
	admin := openBrowser(t, base)
	admin.login("admin", password)
	second := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 524)))
	admin.addMember("min", "min", second)
	for _, name := range []string{"play", "apis"} {
		admin.post("/devices/assign", url.Values{"kind": {"avd"}, "name": {name}, "owner": {"min"}}, http.StatusSeeOther)
	}
	rows := map[string]deviceView{}
	for _, d := range admin.dashboard().Devices {
		rows[d.Name] = d
	}
	if !rows["play"].KeyMismatch || !rows["play"].CanRekey || rows["apis"].KeyMismatch {
		t.Fatalf("only an enforcing image with another first-boot key needs a rekey: %+v", rows)
	}
	admin.post("/avds/rekey", url.Values{"name": {"play"}}, http.StatusSeeOther)
	for _, d := range admin.dashboard().Devices {
		if d.Name == "play" && d.KeyMismatch {
			t.Fatal("rekeying must adopt the assignee's key")
		}
	}
}
