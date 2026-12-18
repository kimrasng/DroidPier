package web

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"droidpier/internal/host"
)

func TestInviteSignUpFixesRoleAndLandsOnOnboarding(t *testing.T) {
	s, base, password := testConsole(t, &fakeHost{avds: map[string]host.AVD{}})
	admin := openBrowser(t, base)
	admin.login("admin", password)
	path := admin.invite(url.Values{"name": {"dana"}, "email": {"dana@example.com"}, "ttl": {"24h"}})
	if page := admin.dashboard(); len(page.Invites) != 1 || page.Invites[0].Status != "pending" || page.Link != nil {
		t.Fatalf("invite must be listed as pending and its link shown only once: %+v", page)
	}
	guest := openBrowser(t, base)
	csrf := guest.tokenCSRF(path)
	form := url.Values{"csrf": {csrf}, "username": {"dana"}, "display_name": {"다나"}, "email": {"dana@example.com"},
		"password": {memberPassword}, "password_confirm": {memberPassword}, "role": {"admin"}, "admin": {"true"}}
	mismatch := cloneForm(form)
	mismatch.Set("password_confirm", "different-password-1")
	guest.request("POST", path, mismatch, http.StatusBadRequest)
	taken := cloneForm(form)
	taken.Set("username", "admin")
	if body := guest.request("POST", path, taken, http.StatusBadRequest); !strings.Contains(body, "이미 사용 중인 사용자 이름") {
		t.Fatal("a taken username must be reported clearly")
	}
	noCSRF := cloneForm(form)
	noCSRF.Del("csrf")
	guest.request("POST", path, noCSRF, http.StatusForbidden)

	req, _ := http.NewRequest("POST", base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := guest.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/#welcome" {
		t.Fatalf("sign-up must redirect away from the token URL to onboarding: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	page := guest.dashboard()
	if page.Viewer.Username != "dana" || page.Viewer.Admin || page.Viewer.Email != "dana@example.com" || page.Notice == "" {
		t.Fatalf("invitee must be signed in as a member, not the role in the form: %+v", page.Viewer)
	}
	if page.InstallHelp == "" && page.Install == nil {
		t.Fatal("onboarding needs install commands or instructions")
	}
	if guest.dashboard().Notice != "" {
		t.Fatal("onboarding notice must be shown once")
	}
	if body := openBrowser(t, base).request("GET", path, nil, http.StatusNotFound); !strings.Contains(body, "만료") {
		t.Fatal("a used invite must show the generic invalid-link page")
	}
	c, _ := s.store.view()
	for _, i := range c.Invites {
		if inviteStatus(i, time.Now()) != "used" || i.UsedBy != "dana" {
			t.Fatalf("invite was not marked used: %+v", i)
		}
	}
}

func cloneForm(v url.Values) url.Values {
	out := url.Values{}
	for k, values := range v {
		out[k] = append([]string(nil), values...)
	}
	return out
}

func TestInvalidInviteLinksLookTheSameAndAreRateLimited(t *testing.T) {
	s, base, password := testConsole(t, &fakeHost{avds: map[string]host.AVD{}})
	admin := openBrowser(t, base)
	admin.login("admin", password)
	expired := admin.invite(url.Values{"name": {"late"}})
	revoked := admin.invite(url.Values{"name": {"gone"}, "role": {"admin"}})
	c, _ := s.store.view()
	if err := s.store.edit(func(c *catalog) error {
		for id, i := range c.Invites {
			if i.Name == "late" {
				i.Expires = time.Now().Add(-time.Second)
				c.Invites[id] = i
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for id, i := range c.Invites {
		if i.Name == "gone" {
			admin.post("/invites/revoke", url.Values{"id": {id}}, http.StatusSeeOther)
		}
	}
	statuses := map[string]string{}
	for _, i := range admin.dashboard().Invites {
		statuses[i.Name] = i.Status
	}
	if statuses["late"] != "expired" || statuses["gone"] != "revoked" {
		t.Fatalf("statuses: %v", statuses)
	}
	wrongSecret := revoked[:strings.Index(revoked, ".")+1] + "WRONGSECRET"
	guest := openBrowser(t, base)
	var bodies []string
	for _, path := range []string{expired, revoked, wrongSecret, "/invite/NOPE.NOPE", "/invite/garbage", "/reset/NOPE.NOPE"} {
		body := guest.request("GET", path, nil, http.StatusNotFound)
		bodies = append(bodies, pageData.FindString(body))
	}
	for _, body := range bodies[1:5] {
		if body != bodies[0] {
			t.Fatal("invalid, expired, revoked and unknown invites must be indistinguishable")
		}
	}
	for range 20 {
		resp, err := guest.client.Get(base + "/invite/NOPE.NOPE")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests {
			return
		}
	}
	t.Fatal("link guessing must be rate limited")
}

func TestPasswordResetLinkReplacesAdminTypedPasswords(t *testing.T) {
	_, base, password := testConsole(t, &fakeHost{avds: map[string]host.AVD{}})
	admin := openBrowser(t, base)
	admin.login("admin", password)
	member := admin.addMember("min", "min", "")
	admin.request("POST", "/users/password", url.Values{"csrf": {admin.csrf}, "username": {"min"}, "password": {"typed-by-admin-123"}}, http.StatusNotFound)
	admin.post("/users/reset", url.Values{"username": {"min"}}, http.StatusSeeOther)
	first := admin.dashboard().Link
	admin.post("/users/reset", url.Values{"username": {"min"}}, http.StatusSeeOther)
	second := admin.dashboard().Link
	admin.post("/users/reset", url.Values{"username": {"admin"}}, http.StatusBadRequest)
	if first == nil || second == nil || first.Kind != "reset" || first.Username != "min" {
		t.Fatalf("reset links missing: %+v %+v", first, second)
	}
	pathOf := func(raw string) string { u, _ := url.Parse(raw); return u.Path }
	guest := openBrowser(t, base)
	guest.request("GET", pathOf(first.URL), nil, http.StatusNotFound)
	path := pathOf(second.URL)
	csrf := guest.tokenCSRF(path)
	next := "a-new-password-for-min"
	guest.request("POST", path, url.Values{"csrf": {csrf}, "password": {"short"}, "password_confirm": {"short"}}, http.StatusBadRequest)
	resp, err := guest.client.PostForm(base+path, url.Values{"csrf": {csrf}, "password": {next}, "password_confirm": {next}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?reset=done" {
		t.Fatalf("reset must redirect to login: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	member.request("GET", "/", nil, http.StatusSeeOther)
	guest.request("GET", path, nil, http.StatusNotFound)
	guest.request("POST", "/login", url.Values{"username": {"min"}, "password": {memberPassword}}, http.StatusUnauthorized)
	guest.login("min", next)
	guest.post("/account/email", url.Values{"email": {"min@example.com"}}, http.StatusSeeOther)
	guest.post("/account/email", url.Values{"email": {"Min <min@example.com>"}}, http.StatusBadRequest)
	if guest.dashboard().Viewer.Email != "min@example.com" {
		t.Fatal("users must be able to set their own email address")
	}
}

func TestSetupAndAdminResetLinks(t *testing.T) {
	dir := t.TempDir()
	link, expires, err := SetupLink(dir, "http://127.0.0.1:8080", "owner")
	if err != nil || !strings.HasPrefix(link, "http://127.0.0.1:8080/invite/") || time.Until(expires) < 23*time.Hour {
		t.Fatalf("setup link: %s %v %v", link, expires, err)
	}
	if _, _, err := SetupLink(dir, "http://127.0.0.1:8080", ""); err != nil {
		t.Fatal(err)
	}
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(t.Context(), st, &fakeHost{avds: map[string]host.AVD{}}, Config{SSHTarget: "test-server", StateDir: dir}, log.New(io.Discard, "", 0))
	if err != nil {
		st.db.Close()
		t.Fatalf("the console must start while the setup link is pending: %v", err)
	}
	h := httptest.NewServer(s.router())
	path := strings.TrimPrefix(link, "http://127.0.0.1:8080")
	guest := openBrowser(t, h.URL)
	guest.request("GET", path, nil, http.StatusNotFound) // Replaced by the second setup link.
	c, _ := st.view()
	var latest string
	for id, i := range c.Invites {
		if inviteStatus(i, time.Now()) == "pending" {
			latest = id
		}
	}
	if latest == "" {
		t.Fatal("no pending setup invite")
	}
	h.Close()
	st.db.Close()

	if _, _, err := ResetLink(dir, "http://127.0.0.1:8080", "nobody"); err == nil {
		t.Fatal("reset-admin must require an existing administrator")
	}
	seedAdmin(t, dir)
	if _, _, err := SetupLink(dir, "http://127.0.0.1:8080", ""); err == nil {
		t.Fatal("init-admin must refuse once an administrator exists")
	}
	reset, _, err := ResetLink(dir, "http://127.0.0.1:8080", "admin")
	if err != nil || !strings.Contains(reset, "/reset/") {
		t.Fatalf("reset link: %s %v", reset, err)
	}
	st, err = openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err = newServer(ctx, st, &fakeHost{avds: map[string]host.AVD{}}, Config{SSHTarget: "test-server", StateDir: dir}, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	h = httptest.NewServer(s.router())
	defer h.Close()
	guest = openBrowser(t, h.URL)
	path = strings.TrimPrefix(reset, "http://127.0.0.1:8080")
	csrf := guest.tokenCSRF(path)
	next := "admin-chose-this-password"
	guest.request("POST", path, url.Values{"csrf": {csrf}, "password": {next}, "password_confirm": {next}}, http.StatusSeeOther)
	guest.login("admin", next)
	if !guest.dashboard().Viewer.Admin {
		t.Fatal("the reset administrator must keep the administrator role")
	}
}

func TestSetupInviteCreatesAdministrator(t *testing.T) {
	dir := t.TempDir()
	link, _, err := SetupLink(dir, "http://127.0.0.1:8080", "")
	if err != nil {
		t.Fatal(err)
	}
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := newServer(ctx, st, &fakeHost{avds: map[string]host.AVD{}}, Config{SSHTarget: "test-server", StateDir: dir}, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s.router())
	defer h.Close()
	guest := openBrowser(t, h.URL)
	path := strings.TrimPrefix(link, "http://127.0.0.1:8080")
	csrf := guest.tokenCSRF(path)
	guest.request("POST", path, url.Values{"csrf": {csrf}, "username": {"owner"}, "password": {memberPassword}, "password_confirm": {memberPassword}}, http.StatusSeeOther)
	if page := guest.dashboard(); !page.Viewer.Admin || page.Viewer.Username != "owner" {
		t.Fatalf("setup link must create an administrator: %+v", page.Viewer)
	}
}
