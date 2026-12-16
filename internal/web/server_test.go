package web

import (
	"context"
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
	name string
	api  int
	key  string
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

func (f *fakeHost) Create(ctx context.Context, name string, api int, key []byte) (host.AVD, error) {
	f.create <- creation{name, api, string(key)}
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
	avd := host.AVD{Name: name, API: api, ADBPort: 5557, Status: "inactive"}
	f.avds[name] = avd
	return avd, nil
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

func testConsole(t *testing.T, f backend) (*server, string, string) {
	t.Helper()
	dir := t.TempDir()
	password, err := AdminPassword(dir, "admin", false)
	if err != nil {
		t.Fatal(err)
	}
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
	admin.request("POST", "/users/add", url.Values{"username": {"tampered"}}, http.StatusForbidden)
	displayName := `민 "Droid" <이름>`
	admin.post("/users/add", url.Values{
		"username": {"min"}, "display_name": {displayName}, "password": {memberPassword},
	}, http.StatusSeeOther)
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
	createForm := url.Values{"name": {"dev35"}, "api": {"35"}, "owner": {"admin"}}
	admin.post("/avds/create", createForm, http.StatusSeeOther)
	select {
	case got := <-f.create:
		if got != (creation{"dev35", 35, key + "\n"}) {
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
	if _, err := AdminPassword(dir, "admin", false); err != nil {
		t.Fatal(err)
	}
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
