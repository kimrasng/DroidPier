package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"droidpier/internal/profile"
)

var inviteTTLs = map[string]time.Duration{"24h": 24 * time.Hour, "72h": 72 * time.Hour, "168h": 7 * 24 * time.Hour}

// linkView shows a freshly created invite or reset link once to the admin.
type linkView struct {
	Kind, Username, Name, Email, URL, Expires string
	Admin, Mailed                             bool
	MailError                                 string
}

type inviteView struct {
	ID, Name, Email, Status, Created, Expires, UsedBy, CreatedBy string
	Admin                                                        bool
}

// tokenView renders the sign-up and password reset pages.
type tokenView struct {
	Kind, CSRF, Error, Expires                  string
	Invalid, Admin                              bool
	Username, DisplayName, Email, Inviter, Help string
}

const invalidLink = "링크가 올바르지 않거나 만료되었습니다. 관리자에게 새 링크를 요청하세요."

func stamp(t time.Time) string { return t.Format(time.RFC3339) }

func (s *server) mailHelp() string {
	if s.mail != nil {
		return ""
	}
	return "메일로 보내려면 web serve에 --smtp-host, --smtp-from(필요하면 --smtp-user와 DROIDPIER_SMTP_PASSWORD)을 지정하세요. 지금은 링크를 복사해 전달합니다."
}

// linkBase is the origin used in links: the public URL when configured,
// otherwise the (already validated) host of the admin's request.
func (s *server) linkBase(r *http.Request) string {
	if s.PublicURL != "" {
		return s.PublicURL
	}
	return "http://" + r.Host
}

func (s *server) showLink(user principal, view *linkView) {
	s.mu.Lock()
	if sess, ok := s.sessions[user.token]; ok {
		sess.link = view
		s.sessions[user.token] = sess
	}
	s.mu.Unlock()
}

// deliver sends the link by mail when possible; failures leave the link to copy.
func (s *server) deliver(r *http.Request, view *linkView, subject, text, html string, err error) {
	if s.mail == nil || view.Email == "" {
		return
	}
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		err = s.mail.send(ctx, view.Email, subject, text, html)
		cancel()
	}
	if err != nil {
		s.logger.Printf("%s 링크 메일을 보내지 못했습니다: %v", view.Kind, err)
		view.MailError = err.Error()
		return
	}
	view.Mailed = true
}

func inviteViews(c catalog, now time.Time) []inviteView {
	var result []inviteView
	for id, i := range c.Invites {
		result = append(result, inviteView{ID: id, Name: i.Name, Email: i.Email, Admin: i.Admin, Status: inviteStatus(i, now),
			Created: stamp(i.Created), Expires: stamp(i.Expires), UsedBy: i.UsedBy, CreatedBy: i.CreatedBy})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Created > result[j].Created })
	return result
}

func (s *server) createInvite(w http.ResponseWriter, r *http.Request, user principal) {
	name := strings.TrimSpace(r.PostForm.Get("name"))
	email := strings.TrimSpace(r.PostForm.Get("email"))
	role := r.PostForm.Get("role")
	ttl, ok := inviteTTLs[r.PostForm.Get("ttl")]
	if !ok || (role != "member" && role != "admin") {
		s.finish(w, r, user, formError("역할과 유효 기간을 확인하세요."), "")
		return
	}
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 {
		s.finish(w, r, user, formError("이름 또는 메모는 80자 이하여야 합니다."), "")
		return
	}
	if email != "" {
		if email, ok = validEmail(email); !ok {
			s.finish(w, r, user, formError("이메일 주소를 확인하세요."), "")
			return
		}
	}
	var token string
	var created invite
	err := s.store.edit(func(c *catalog) error {
		var id string
		id, token = addInvite(c, invite{Admin: role == "admin", Name: name, Email: email, CreatedBy: user.Username}, ttl)
		created = c.Invites[id]
		return nil
	})
	if err != nil {
		s.finish(w, r, user, err, "")
		return
	}
	view := &linkView{Kind: "invite", Name: name, Email: email, Admin: created.Admin, URL: s.linkBase(r) + "/invite/" + token, Expires: stamp(created.Expires)}
	subject, text, html, err := inviteMail(user.DisplayName, created.Admin, view.URL, created.Expires)
	s.deliver(r, view, subject, text, html, err)
	s.showLink(user, view)
	s.finish(w, r, user, nil, "초대 링크를 만들었습니다.")
}

// resendInvite rotates a pending invite's secret: only hashes are stored, so
// the previous link cannot be shown again and stops working.
func (s *server) resendInvite(w http.ResponseWriter, r *http.Request, user principal) {
	id := r.PostForm.Get("id")
	var token string
	var updated invite
	err := s.store.edit(func(c *catalog) error {
		i, ok := c.Invites[id]
		if !ok || inviteStatus(i, time.Now()) != "pending" {
			return formError("대기 중인 초대를 찾을 수 없습니다.")
		}
		var hash []byte
		_, token, hash = newSecret()
		token = id + token[strings.Index(token, "."):]
		now := time.Now()
		i.Secret, i.Expires, i.Created = hash, now.Add(i.Expires.Sub(i.Created)), now
		c.Invites[id] = i
		updated = i
		return nil
	})
	if err != nil {
		s.finish(w, r, user, err, "")
		return
	}
	view := &linkView{Kind: "invite", Name: updated.Name, Email: updated.Email, Admin: updated.Admin, URL: s.linkBase(r) + "/invite/" + token, Expires: stamp(updated.Expires)}
	subject, text, html, err := inviteMail(user.DisplayName, updated.Admin, view.URL, updated.Expires)
	s.deliver(r, view, subject, text, html, err)
	s.showLink(user, view)
	s.finish(w, r, user, nil, "새 초대 링크를 만들었습니다. 이전 링크는 더 이상 쓸 수 없습니다.")
}

func (s *server) revokeInvite(w http.ResponseWriter, r *http.Request, user principal) {
	id := r.PostForm.Get("id")
	err := s.store.edit(func(c *catalog) error {
		i, ok := c.Invites[id]
		if !ok || inviteStatus(i, time.Now()) != "pending" {
			return formError("대기 중인 초대를 찾을 수 없습니다.")
		}
		i.Revoked = true
		c.Invites[id] = i
		return nil
	})
	s.finish(w, r, user, err, "초대를 취소했습니다.")
}

func (s *server) issueReset(w http.ResponseWriter, r *http.Request, user principal) {
	username := r.PostForm.Get("username")
	var token string
	var expires time.Time
	var target account
	err := s.store.edit(func(c *catalog) error {
		a, ok := c.Users[username]
		if !ok || a.Admin || a.Disabled {
			return formError("비밀번호를 재설정할 활성 일반 사용자를 찾을 수 없습니다.")
		}
		target = a
		token, expires = addReset(c, username, resetTTL)
		return nil
	})
	if err != nil {
		s.finish(w, r, user, err, "")
		return
	}
	view := &linkView{Kind: "reset", Username: username, Name: target.DisplayName, Email: target.Email,
		URL: s.linkBase(r) + "/reset/" + token, Expires: stamp(expires)}
	subject, text, html, err := resetMail(username, view.URL, expires)
	s.deliver(r, view, subject, text, html, err)
	s.showLink(user, view)
	s.finish(w, r, user, nil, "비밀번호 재설정 링크를 만들었습니다. 이전 재설정 링크는 무효가 됩니다.")
}

// formToken protects token forms before a session exists; it binds the form
// to the link so other sites cannot submit it.
func (s *server) formToken(kind, id string) string {
	mac := hmac.New(sha256.New, s.formKey)
	mac.Write([]byte(kind + ":" + id))
	return hex.EncodeToString(mac.Sum(nil))
}

// lookupInvite and lookupReset return the record for a valid, unused link.
// Every failure looks the same to the visitor.
func lookupInvite(c catalog, id string, hash []byte) (invite, bool) {
	i, ok := c.Invites[id]
	if !ok {
		subtle.ConstantTimeCompare(hash, hash)
		return invite{}, false
	}
	valid := subtle.ConstantTimeCompare(i.Secret, hash) == 1
	return i, valid && inviteStatus(i, time.Now()) == "pending"
}

func lookupReset(c catalog, id string, hash []byte) (resetToken, bool) {
	t, ok := c.Resets[id]
	if !ok {
		subtle.ConstantTimeCompare(hash, hash)
		return resetToken{}, false
	}
	valid := subtle.ConstantTimeCompare(t.Secret, hash) == 1
	a, exists := c.Users[t.Owner]
	return t, valid && time.Now().Before(t.Expires) && exists && !a.Disabled
}

func (s *server) allowToken(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return allowRate(&s.tokenUses, 20, now)
}

// tokenView looks up the link in the request path.
func (s *server) tokenState(kind string, r *http.Request) (string, tokenView, bool, error) {
	id, hash, ok := splitSecret(r.PathValue("token"))
	view := tokenView{Kind: kind, Invalid: true, Error: invalidLink}
	if !ok {
		return "", view, false, nil
	}
	c, err := s.store.view()
	if err != nil {
		return "", view, false, err
	}
	switch kind {
	case "invite":
		i, valid := lookupInvite(c, id, hash)
		if !valid {
			return "", view, false, nil
		}
		view = tokenView{Kind: kind, Admin: i.Admin, DisplayName: i.Name, Email: i.Email, Expires: stamp(i.Expires),
			Inviter: c.Users[i.CreatedBy].DisplayName, Help: "사용자 이름은 소문자, 숫자, 하이픈으로 1~32자입니다. 비밀번호는 12~72바이트로 정하세요."}
		if profile.ValidateName(i.Name) == nil {
			view.Username = i.Name
		}
	default:
		t, valid := lookupReset(c, id, hash)
		if !valid {
			return "", view, false, nil
		}
		view = tokenView{Kind: kind, Username: t.Owner, Expires: stamp(t.Expires), Help: "비밀번호는 12~72바이트로 정하세요. 변경하면 이 계정의 모든 세션이 종료됩니다."}
	}
	view.CSRF = s.formToken(kind, id)
	return id, view, true, nil
}

func (s *server) tokenPage(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.allowToken(time.Now()) {
			w.Header().Set("Retry-After", "60")
			s.render(w, http.StatusTooManyRequests, "token", tokenView{Kind: kind, Invalid: true, Error: "요청이 너무 많습니다. 잠시 후 다시 여세요."})
			return
		}
		_, view, ok, err := s.tokenState(kind, r)
		if err != nil {
			s.databaseError(w, err)
			return
		}
		status := http.StatusOK
		if !ok {
			status = http.StatusNotFound
		}
		s.render(w, status, "token", view)
	}
}

func (s *server) tokenSubmit(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.allowToken(time.Now()) {
			w.Header().Set("Retry-After", "60")
			s.render(w, http.StatusTooManyRequests, "token", tokenView{Kind: kind, Invalid: true, Error: "요청이 너무 많습니다. 잠시 후 다시 시도하세요."})
			return
		}
		if !parseForm(w, r) {
			return
		}
		id, view, ok, err := s.tokenState(kind, r)
		if err != nil {
			s.databaseError(w, err)
			return
		}
		if !ok {
			s.render(w, http.StatusNotFound, "token", view)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(view.CSRF)) != 1 {
			http.Error(w, "양식을 확인할 수 없습니다. 링크를 다시 여세요.", http.StatusForbidden)
			return
		}
		password := r.PostForm.Get("password")
		if password != r.PostForm.Get("password_confirm") {
			view.Error = "두 비밀번호가 일치하지 않습니다."
			s.keepFields(&view, r)
			s.render(w, http.StatusBadRequest, "token", view)
			return
		}
		hash, err := passwordHash(password)
		if err != nil {
			view.Error = err.Error()
			s.keepFields(&view, r)
			s.render(w, http.StatusBadRequest, "token", view)
			return
		}
		_, linkHash, _ := splitSecret(r.PathValue("token"))
		if kind == "reset" {
			err = s.store.edit(func(c *catalog) error {
				t, valid := lookupReset(*c, id, linkHash)
				if !valid {
					return formError(invalidLink)
				}
				a := c.Users[t.Owner]
				a.Password = hash
				a.Revision++ // Ends every existing session of the account.
				c.Users[t.Owner] = a
				for other, pending := range c.Resets {
					if pending.Owner == t.Owner {
						delete(c.Resets, other)
					}
				}
				return nil
			})
			if s.tokenFailed(w, view, err) {
				return
			}
			http.Redirect(w, r, "/login?reset=done", http.StatusSeeOther)
			return
		}
		s.signUp(w, r, id, linkHash, view, hash)
	}
}

func (s *server) keepFields(view *tokenView, r *http.Request) {
	if view.Kind == "invite" {
		view.Username, view.DisplayName, view.Email = r.PostForm.Get("username"), r.PostForm.Get("display_name"), r.PostForm.Get("email")
	}
}

// tokenFailed renders form errors on the token page and reports whether err was set.
func (s *server) tokenFailed(w http.ResponseWriter, view tokenView, err error) bool {
	if err == nil {
		return false
	}
	var issue formError
	if !errors.As(err, &issue) {
		s.databaseError(w, err)
		return true
	}
	view.Error = issue.Error()
	status := http.StatusBadRequest
	if issue.Error() == invalidLink {
		view = tokenView{Kind: view.Kind, Invalid: true, Error: invalidLink}
		status = http.StatusNotFound
	}
	s.render(w, status, "token", view)
	return true
}

func (s *server) signUp(w http.ResponseWriter, r *http.Request, id string, linkHash []byte, view tokenView, hash []byte) {
	s.keepFields(&view, r)
	username := r.PostForm.Get("username")
	name := strings.TrimSpace(r.PostForm.Get("display_name"))
	email := strings.TrimSpace(r.PostForm.Get("email"))
	var issue formError
	switch {
	case profile.ValidateName(username) != nil:
		issue = "사용자 이름은 소문자, 숫자, 하이픈으로 1~32자여야 하며 문자나 숫자로 시작해야 합니다."
	case !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80:
		issue = "표시 이름은 80자 이하여야 합니다."
	}
	if email != "" && issue == "" {
		var ok bool
		if email, ok = validEmail(email); !ok {
			issue = "이메일 주소를 확인하세요."
		}
	}
	key, err := normalizeKey(r.PostForm.Get("adb_key"))
	if issue == "" && err != nil {
		issue = formError(err.Error())
	}
	if issue != "" {
		s.tokenFailed(w, view, issue)
		return
	}
	if name == "" {
		name = username
	}
	var created account
	err = s.store.edit(func(c *catalog) error {
		i, valid := lookupInvite(*c, id, linkHash)
		if !valid {
			return formError(invalidLink)
		}
		if _, exists := c.Users[username]; exists {
			return formError("이미 사용 중인 사용자 이름입니다. 다른 이름을 고르세요.")
		}
		// The role comes only from the invite, never from the submitted form.
		created = account{Username: username, DisplayName: name, Admin: i.Admin, Password: hash, Revision: 1, ADBKey: key, Email: email}
		c.Users[username] = created
		i.UsedBy, i.Used = username, time.Now()
		c.Invites[id] = i
		return nil
	})
	if s.tokenFailed(w, view, err) {
		return
	}
	s.logger.Printf("초대 링크로 %s 사용자가 가입했습니다.", username)
	install, err := s.newInstall(username)
	if err != nil {
		install = nil
	}
	s.startSession(w, r, created, func(sess *session) {
		sess.install = install
		sess.notice = "가입을 마쳤습니다. 아래 명령으로 노트북을 연결하세요."
	})
	// Leave the token URL so it stays out of history and Referer headers.
	http.Redirect(w, r, "/#welcome", http.StatusSeeOther)
}
