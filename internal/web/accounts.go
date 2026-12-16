package web

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"droidpier/internal/host"
	"droidpier/internal/profile"
	"golang.org/x/crypto/bcrypt"
)

type formError string

func (e formError) Error() string { return string(e) }

type loginView struct{ Error string }

func (s *server) loginPage(w http.ResponseWriter, _ *http.Request) {
	s.render(w, http.StatusOK, "login", loginView{})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.allowLogin(time.Now()) {
		w.Header().Set("Retry-After", "60")
		s.render(w, http.StatusTooManyRequests, "login", loginView{"잠시 후 다시 로그인하세요."})
		return
	}
	c, err := s.store.view()
	if err != nil {
		s.databaseError(w, err)
		return
	}
	a, exists := c.Users[r.PostForm.Get("username")]
	hash := s.dummyHash
	if exists {
		hash = a.Password
	}
	password := r.PostForm.Get("password")
	if len(password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || !exists || a.Disabled {
		s.render(w, http.StatusUnauthorized, "login", loginView{"사용자 이름 또는 비밀번호를 확인하세요."})
		return
	}
	now := time.Now()
	token := rand.Text()
	sess := session{username: a.Username, revision: a.Revision, csrf: rand.Text(), expires: now.Add(12 * time.Hour)}
	old, _ := r.Cookie(sessionCookie)
	s.mu.Lock()
	if old != nil {
		delete(s.sessions, old.Value)
	}
	var oldest string
	for id, existing := range s.sessions {
		if !now.Before(existing.expires) {
			delete(s.sessions, id)
			continue
		}
		if oldest == "" || existing.expires.Before(s.sessions[oldest].expires) {
			oldest = id
		}
	}
	if len(s.sessions) >= 256 {
		delete(s.sessions, oldest)
	}
	s.sessions[token] = sess
	s.mu.Unlock()
	setSessionCookie(w, token, sess.expires, 0)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *server) allowLogin(now time.Time) bool {
	// The listener is reached via the local machine or an SSH tunnel, so
	// client IPs do not distinguish users here.
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	first := 0
	for first < len(s.logins) && !s.logins[first].After(cutoff) {
		first++
	}
	s.logins = s.logins[first:]
	if len(s.logins) >= 20 {
		return false
	}
	s.logins = append(s.logins, now)
	return true
}

func setSessionCookie(w http.ResponseWriter, token string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Expires: expires, MaxAge: maxAge,
	})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request, user principal) {
	s.mu.Lock()
	delete(s.sessions, user.token)
	s.mu.Unlock()
	setSessionCookie(w, "", time.Unix(1, 0), -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *server) addUser(w http.ResponseWriter, r *http.Request, principal principal) {
	username := r.PostForm.Get("username")
	name := strings.TrimSpace(r.PostForm.Get("display_name"))
	if err := profile.ValidateName(username); err != nil {
		s.finish(w, r, principal, formError("사용자 이름은 소문자, 숫자, 하이픈으로 1~32자여야 합니다."), "")
		return
	}
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 {
		s.finish(w, r, principal, formError("표시 이름은 80자 이하여야 합니다."), "")
		return
	}
	if name == "" {
		name = username
	}
	key, err := normalizeKey(r.PostForm.Get("adb_key"))
	if err != nil {
		s.finish(w, r, principal, err, "")
		return
	}
	hash, err := passwordHash(r.PostForm.Get("password"))
	if err != nil {
		s.finish(w, r, principal, formError(err.Error()), "")
		return
	}
	err = s.store.edit(func(c *catalog) error {
		if _, exists := c.Users[username]; exists {
			return formError("이미 사용 중인 사용자 이름입니다.")
		}
		c.Users[username] = account{
			Username: username, DisplayName: name, Password: hash, Revision: 1, ADBKey: key,
		}
		return nil
	})
	s.finish(w, r, principal, err, "사용자를 등록했습니다.")
}

func (s *server) setUserState(w http.ResponseWriter, r *http.Request, user principal) {
	action := r.PostForm.Get("action")
	if action != "enable" && action != "disable" {
		s.finish(w, r, user, formError("계정 상태를 확인하세요."), "")
		return
	}
	err := s.updateMember(r.PostForm.Get("username"), func(a *account) {
		a.Disabled = action == "disable"
		a.Revision++
	})
	s.finish(w, r, user, err, "사용자 상태를 변경했습니다.")
}

func (s *server) resetPassword(w http.ResponseWriter, r *http.Request, user principal) {
	hash, err := passwordHash(r.PostForm.Get("password"))
	if err != nil {
		s.finish(w, r, user, formError(err.Error()), "")
		return
	}
	err = s.updateMember(r.PostForm.Get("username"), func(a *account) {
		a.Password = hash
		a.Revision++
	})
	s.finish(w, r, user, err, "사용자의 비밀번호를 변경했습니다.")
}

func (s *server) updateUserKey(w http.ResponseWriter, r *http.Request, user principal) {
	key, err := normalizeKey(r.PostForm.Get("adb_key"))
	if err == nil {
		err = s.updateMember(r.PostForm.Get("username"), func(a *account) { a.ADBKey = key })
	}
	s.finish(w, r, user, err, "사용자의 ADB 공개 키를 변경했습니다.")
}

func (s *server) updateMember(username string, edit func(*account)) error {
	return s.store.edit(func(c *catalog) error {
		a, ok := c.Users[username]
		if !ok || a.Admin {
			return formError("관리할 일반 사용자를 찾을 수 없습니다.")
		}
		edit(&a)
		c.Users[username] = a
		return nil
	})
}

func (s *server) changeKey(w http.ResponseWriter, r *http.Request, user principal) {
	key, err := normalizeKey(r.PostForm.Get("adb_key"))
	if err == nil {
		err = s.updateSelf(user, func(a *account) { a.ADBKey = key })
	}
	s.finish(w, r, user, err, "ADB 공개 키를 변경했습니다.")
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request, user principal) {
	if bcrypt.CompareHashAndPassword(user.Password, []byte(r.PostForm.Get("current_password"))) != nil {
		s.finish(w, r, user, formError("현재 비밀번호가 일치하지 않습니다."), "")
		return
	}
	hash, err := passwordHash(r.PostForm.Get("password"))
	if err != nil {
		s.finish(w, r, user, formError(err.Error()), "")
		return
	}
	err = s.updateSelf(user, func(a *account) {
		a.Password = hash
		a.Revision++
	})
	if err != nil {
		s.finish(w, r, user, err, "")
		return
	}
	s.logout(w, r, user)
}

func (s *server) updateSelf(user principal, edit func(*account)) error {
	return s.store.edit(func(c *catalog) error {
		a := c.Users[user.Username]
		if a.Disabled || a.Revision != user.Revision {
			return formError("계정 상태가 바뀌었습니다. 다시 로그인하세요.")
		}
		edit(&a)
		c.Users[a.Username] = a
		return nil
	})
}

func normalizeKey(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	key, err := host.NormalizePublicKey([]byte(raw))
	if err != nil {
		return "", formError("Android SDK의 adbkey.pub에 있는 ADB 공개 키 한 개를 입력하세요.")
	}
	return string(key), nil
}

func (s *server) finish(w http.ResponseWriter, r *http.Request, user principal, err error, success string) {
	if err != nil {
		var issue formError
		if errors.As(err, &issue) {
			s.dashboard(w, r, user, http.StatusBadRequest, "", issue.Error())
		} else {
			s.databaseError(w, err)
		}
		return
	}
	// Assignment, account and laptop changes all affect SSH forwarding rights.
	s.syncKeys()
	s.mu.Lock()
	if sess, ok := s.sessions[user.token]; ok {
		sess.notice = success
		s.sessions[user.token] = sess
	}
	s.mu.Unlock()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
