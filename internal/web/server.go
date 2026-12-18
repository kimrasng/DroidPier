package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"droidpier/internal/host"
	"droidpier/internal/profile"
)

//go:embed templates/index.html all:static
var assets embed.FS

const sessionCookie = "droidpier_session"

var staticFiles = map[string]string{
	"app.js":                        "text/javascript; charset=utf-8",
	"theme.js":                      "text/javascript; charset=utf-8",
	"app.css":                       "text/css; charset=utf-8",
	"inter-latin-wght-normal.woff2": "font/woff2",
	"licenses.md":                   "text/plain; charset=utf-8",
	"inter-OFL.txt":                 "text/plain; charset=utf-8",
	"shadcn-LICENSE.txt":            "text/plain; charset=utf-8",
}

type backend interface {
	List(context.Context) ([]host.AVD, error)
	Create(context.Context, string, int, string, []byte) (host.AVD, error)
	SetRunning(context.Context, string, bool) error
	Rekey(context.Context, string, []byte) error
	ConsoleToken(context.Context, string) (string, error)
}

type session struct {
	username string
	revision uint64
	csrf     string
	expires  time.Time
	notice   string
	install  *installView
	link     *linkView
}

type server struct {
	Config
	store     store
	host      backend
	ctx       context.Context
	logger    *log.Logger
	templates *template.Template
	hosts     map[string]bool
	mu        sync.Mutex
	sessions  map[string]session
	logins    []time.Time
	tokenUses []time.Time
	formKey   []byte
	mail      *mailer
	jobs      sync.WaitGroup
	hostOps   sync.Mutex
	keys      sync.Mutex
	dummyHash []byte
	// restartSSHD terminates forwarding sessions after permissions shrink.
	restartSSHD func(context.Context) error
}

// Config holds the web console's runtime options.
type Config struct {
	Listen    []string
	StateDir  string
	SSHTarget string
	// PublicURL is the tailnet URL embedded in laptop install commands.
	PublicURL  string
	ReleaseDir string
	Mail       MailConfig
}

// Tailscale assigns tailnet addresses from these ranges; WireGuard encrypts the traffic.
var tailnets = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd7a:115c:a1e0::/48")}

func isTailnet(name string) bool {
	ip, err := netip.ParseAddr(name)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	for _, prefix := range tailnets {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func checkListen(address, flag string) (string, error) {
	hostIP, _, err := net.SplitHostPort(address)
	if err != nil || (!isLoopback(hostIP) && !isTailnet(hostIP)) {
		return "", fmt.Errorf("%s에는 루프백 주소나 Tailscale 주소를 지정하세요 (예: 127.0.0.1:8080, 100.64.0.10:8080).", flag)
	}
	return hostIP, nil
}

func checkPublicURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || strings.TrimRight(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("--public-url은 http://HOST:PORT 형식이어야 합니다.")
	}
	return u.Scheme + "://" + u.Host, nil
}

// Serve runs the dashboard on loopback and, when requested, tailnet addresses.
func Serve(ctx context.Context, cfg Config, out io.Writer) error {
	if len(cfg.Listen) == 0 {
		cfg.Listen = []string{"127.0.0.1:8080"}
	}
	for _, address := range cfg.Listen {
		hostIP, err := checkListen(address, "--listen")
		if err != nil {
			return err
		}
		if cfg.PublicURL == "" && !isLoopback(hostIP) {
			cfg.PublicURL = "http://" + address
		}
	}
	if cfg.PublicURL != "" {
		var err error
		if cfg.PublicURL, err = checkPublicURL(cfg.PublicURL); err != nil {
			return err
		}
	}
	if cfg.ReleaseDir == "" {
		cfg.ReleaseDir = filepath.Join(cfg.StateDir, "releases")
	}
	if err := (profile.Profile{Name: "droidpier", Kind: profile.AVD, SSH: cfg.SSHTarget, Port: 5555}).Validate(); err != nil {
		return fmt.Errorf("--ssh-target: %w", err)
	}
	for name := range staticFiles {
		if _, err := assets.ReadFile("static/bundle/" + name); err != nil {
			return errors.New("웹 리소스가 포함되지 않았습니다. npm ci --prefix web 및 npm run build --prefix web 실행 후 Go 바이너리를 다시 빌드하세요.")
		}
	}
	st, err := openStore(cfg.StateDir)
	if err != nil {
		return err
	}
	defer st.db.Close()
	serverCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s, err := newServer(serverCtx, st, host.Manager{}, cfg, log.New(out, "", log.LstdFlags))
	if err != nil {
		return err
	}
	var listeners []net.Listener
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	for _, address := range cfg.Listen {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return err
		}
		listeners = append(listeners, listener)
		ip := listener.Addr().(*net.TCPAddr).IP
		if !ip.IsLoopback() && !isTailnet(ip.String()) {
			return errors.New("웹 콘솔은 루프백 또는 Tailscale 인터페이스에서만 실행할 수 있습니다.")
		}
		if !ip.IsLoopback() {
			fmt.Fprintf(out, "DroidPier 웹: http://%s (평문 HTTP이므로 Tailscale 등 암호화된 사설망에서만 사용하세요)\n", listener.Addr())
		} else {
			fmt.Fprintf(out, "DroidPier 웹: http://%s\n", listener.Addr())
		}
	}
	if cfg.PublicURL != "" {
		fmt.Fprintf(out, "노트북 설치 주소: %s/install.sh\n", cfg.PublicURL)
	}
	httpServer := &http.Server{
		Handler: s.router(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 5 * time.Minute, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return serverCtx },
	}
	s.jobs.Go(func() { s.watchKeys() })
	served := make(chan error, len(listeners))
	for _, l := range listeners {
		go func() { served <- httpServer.Serve(l) }()
	}
	select {
	case <-ctx.Done():
	case err = <-served:
	}
	cancel()
	shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if e := httpServer.Shutdown(shutdown); e != nil {
		_ = httpServer.Close()
		if err == nil {
			err = e
		}
	}
	s.jobs.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func newServer(ctx context.Context, st store, manager backend, cfg Config, logger *log.Logger) (*server, error) {
	templates, err := template.ParseFS(assets, "templates/index.html")
	if err != nil {
		return nil, err
	}
	c, err := st.view()
	if err != nil {
		return nil, err
	}
	pendingSetup := false
	for _, i := range c.Invites {
		pendingSetup = pendingSetup || (i.Admin && inviteStatus(i, time.Now()) == "pending")
	}
	if len(c.Users) == 0 && !pendingSetup {
		return nil, errors.New("먼저 remote-android web init-admin으로 관리자 설정 링크를 만드세요.")
	}
	mail, err := newMailer(cfg.Mail)
	if err != nil {
		return nil, err
	}
	if err := st.edit(func(c *catalog) error {
		for name, task := range c.Jobs {
			if task.Running {
				task.Running = false
				task.Error = "이전 서버 실행이 중단되었습니다. 호스트의 AVD 상태를 확인하세요."
				c.Jobs[name] = task
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	hash, err := passwordHash(rand.Text())
	if err != nil {
		return nil, err
	}
	hosts := make(map[string]bool)
	for _, address := range cfg.Listen {
		if name, _, err := net.SplitHostPort(address); err == nil {
			hosts[strings.ToLower(strings.Trim(name, "[]"))] = true
		}
	}
	if u, err := url.Parse(cfg.PublicURL); err == nil && u.Hostname() != "" {
		hosts[strings.ToLower(u.Hostname())] = true
	}
	return &server{
		Config: cfg, store: st, host: manager, ctx: ctx, logger: logger, hosts: hosts,
		templates: templates, sessions: make(map[string]session), dummyHash: hash,
		restartSSHD: restartSSHD, mail: mail, formKey: []byte(rand.Text() + rand.Text()),
	}, nil
}

func isLoopback(name string) bool {
	if strings.EqualFold(name, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(name)
	return err == nil && ip.IsLoopback()
}

func (s *server) router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("GET /static/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		contentType, ok := staticFiles[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := assets.ReadFile("static/bundle/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /logout", s.post(false, s.logout))
	mux.HandleFunc("POST /account/password", s.post(false, s.changePassword))
	mux.HandleFunc("POST /account/key", s.post(false, s.changeKey))
	mux.HandleFunc("POST /account/email", s.post(false, s.changeEmail))
	mux.HandleFunc("POST /users/state", s.post(true, s.setUserState))
	mux.HandleFunc("POST /users/reset", s.post(true, s.issueReset))
	mux.HandleFunc("POST /invites/create", s.post(true, s.createInvite))
	mux.HandleFunc("POST /invites/resend", s.post(true, s.resendInvite))
	mux.HandleFunc("POST /invites/revoke", s.post(true, s.revokeInvite))
	mux.HandleFunc("GET /invite/{token}", s.tokenPage("invite"))
	mux.HandleFunc("POST /invite/{token}", s.tokenSubmit("invite"))
	mux.HandleFunc("GET /reset/{token}", s.tokenPage("reset"))
	mux.HandleFunc("POST /reset/{token}", s.tokenSubmit("reset"))
	mux.HandleFunc("POST /users/key", s.post(true, s.updateUserKey))
	mux.HandleFunc("POST /devices/phone", s.post(true, s.savePhone))
	mux.HandleFunc("POST /devices/assign", s.post(true, s.assignDevice))
	mux.HandleFunc("POST /avds/create", s.post(true, s.createAVD))
	mux.HandleFunc("POST /avds/state", s.post(false, s.setAVDState))
	mux.HandleFunc("POST /avds/rekey", s.post(true, s.rekeyAVD))
	mux.HandleFunc("POST /account/install", s.post(false, s.issueOwnInstall))
	mux.HandleFunc("POST /users/install", s.post(true, s.issueUserInstall))
	mux.HandleFunc("POST /laptops/revoke", s.post(false, s.revokeLaptop))
	mux.HandleFunc("GET /install.sh", s.installScript)
	mux.HandleFunc("GET /install.ps1", s.installScript)
	mux.HandleFunc("GET /download/remote-android", s.download)
	mux.HandleFunc("GET /download/remote-android.sha256", s.download)
	s.registerStudioPlugin(mux)
	mux.HandleFunc("POST /api/join", s.apiJoin)
	mux.HandleFunc("GET /api/devices", s.apiDevices)
	mux.HandleFunc("POST /api/leave", s.apiLeave)
	mux.HandleFunc("POST /api/avds/state", s.apiAVDState)
	protected := http.NewCrossOriginProtection().Handler(mux)
	devTools := os.Getenv("DROIDPIER_DEV_TOOLS") == "1"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// same-origin keeps the Origin header on form posts; no-referrer sends
		// "Origin: null", which fails cross-origin checks on plain-HTTP tailnet hosts.
		w.Header().Set("Referrer-Policy", "same-origin")
		nonce := ""
		policy := "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; connect-src https://www.react-grab.com; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
		if !devTools {
			nonce = rand.Text()
			policy = "default-src 'none'; script-src 'self'; style-src 'self' 'nonce-" + nonce + "'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
		}
		w.Header().Set("Content-Security-Policy", policy)
		w = &nonceWriter{ResponseWriter: w, nonce: nonce}
		target, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			target = strings.Trim(r.Host, "[]")
		}
		// Rejecting unknown Host names defends against DNS rebinding.
		if !isLoopback(target) && !s.hosts[strings.ToLower(target)] {
			http.Error(w, "허용되지 않은 호스트 이름입니다. 콘솔의 루프백 또는 설정된 공개 주소로 접속하세요.", http.StatusForbidden)
			return
		}
		protected.ServeHTTP(w, r)
	})
}

// nonceWriter carries the per-response style nonce to render.
type nonceWriter struct {
	http.ResponseWriter
	nonce string
}

func (s *server) render(w http.ResponseWriter, status int, screen string, view any) {
	data, err := json.Marshal(view)
	if err != nil {
		s.logger.Printf("화면 데이터 오류: %v", err)
		http.Error(w, "화면을 표시하지 못했습니다.", http.StatusInternalServerError)
		return
	}
	nonce := ""
	if nw, ok := w.(*nonceWriter); ok {
		nonce = nw.nonce
	}
	page := struct{ Screen, View, Nonce string }{screen, string(data), nonce}
	var buf bytes.Buffer
	if err := s.templates.ExecuteTemplate(&buf, "index.html", page); err != nil {
		s.logger.Printf("템플릿 오류: %v", err)
		http.Error(w, "화면을 표시하지 못했습니다.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

type principal struct {
	account
	session
	token string
}

func (s *server) authenticate(r *http.Request) (principal, bool, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return principal{}, false, nil
	}
	s.mu.Lock()
	sess, ok := s.sessions[cookie.Value]
	s.mu.Unlock()
	if !ok || !time.Now().Before(sess.expires) {
		return principal{}, false, nil
	}
	c, err := s.store.view()
	if err != nil {
		return principal{}, false, err
	}
	account, ok := c.Users[sess.username]
	if !ok || account.Disabled || account.Revision != sess.revision {
		return principal{}, false, nil
	}
	return principal{account, sess, cookie.Value}, true, nil
}

type userPost func(http.ResponseWriter, *http.Request, principal)

func (s *server) post(admin bool, handler userPost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok, err := s.authenticate(r)
		if err != nil {
			s.databaseError(w, err)
			return
		}
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if admin && !user.Admin {
			http.Error(w, "관리자 권한이 필요합니다.", http.StatusForbidden)
			return
		}
		if !parseForm(w, r) {
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(user.csrf)) != 1 {
			http.Error(w, "세션을 확인할 수 없습니다. 화면을 새로고침하세요.", http.StatusForbidden)
			return
		}
		handler(w, r, user)
	}
}

func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 24<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "폼 입력을 읽을 수 없습니다.", http.StatusBadRequest)
		return false
	}
	return true
}

func (s *server) databaseError(w http.ResponseWriter, err error) {
	s.logger.Printf("웹 데이터베이스 오류: %v", err)
	http.Error(w, "웹 데이터를 처리하지 못했습니다.", http.StatusInternalServerError)
}

// LinkBase returns the console origin for links printed by CLI commands.
func LinkBase(listen, publicURL string) (string, error) {
	if publicURL != "" {
		return checkPublicURL(publicURL)
	}
	if _, err := checkListen(listen, "--listen"); err != nil {
		return "", err
	}
	return "http://" + listen, nil
}
