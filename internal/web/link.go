package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"droidpier/internal/host"
	"droidpier/internal/link"
	"droidpier/internal/profile"
	"golang.org/x/crypto/ssh"
)

const installTTL = 10 * time.Minute

type installView struct {
	Username, Command, Expires string
}

type laptopView struct {
	ID, Owner, Name, Created, LastSeen string
}

func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// newSecret returns an "ID.SECRET" token; only the secret's hash is stored.
func newSecret() (id, token string, hash []byte) {
	id, secret := rand.Text()[:12], rand.Text()
	return id, id + "." + secret, hashSecret(secret)
}

func splitSecret(token string) (string, []byte, bool) {
	id, secret, ok := strings.Cut(token, ".")
	if !ok || id == "" || secret == "" || len(token) > 128 {
		return "", nil, false
	}
	return id, hashSecret(secret), true
}

func (s *server) installHelp() string {
	if s.PublicURL == "" {
		return "웹 콘솔을 Tailscale 주소로도 실행해야 설치 명령을 만들 수 있습니다. 예: remote-android web serve --listen 127.0.0.1:8080 --listen <Tailscale IP>:8080"
	}
	if !s.sshdConfigured() {
		return "호스트에서 remote-android web sshd-setup --listen <Tailscale IP>:2222를 먼저 실행해야 합니다."
	}
	return ""
}

func (s *server) issueInstall(w http.ResponseWriter, r *http.Request, user principal, username string) {
	if help := s.installHelp(); help != "" {
		s.finish(w, r, user, formError(help), "")
		return
	}
	id, token, hash := newSecret()
	expires := time.Now().Add(installTTL)
	err := s.store.edit(func(c *catalog) error {
		a, ok := c.Users[username]
		if !ok || a.Disabled {
			return formError("활성 사용자를 찾을 수 없습니다.")
		}
		now := time.Now()
		for key, t := range c.Installs {
			// Issuing a new command invalidates the user's previous one.
			if t.Owner == username || !now.Before(t.Expires) {
				delete(c.Installs, key)
			}
		}
		c.Installs[id] = installToken{Owner: username, Secret: hash, Expires: expires}
		return nil
	})
	if err != nil {
		s.finish(w, r, user, err, "")
		return
	}
	s.mu.Lock()
	if sess, ok := s.sessions[user.token]; ok {
		sess.install = &installView{
			Username: username,
			Command:  fmt.Sprintf("curl -fsSL %s/install.sh | sh -s -- %s", s.PublicURL, token),
			Expires:  expires.Format("15:04"),
		}
		s.sessions[user.token] = sess
	}
	s.mu.Unlock()
	s.finish(w, r, user, nil, "설치 명령을 만들었습니다. 10분 안에 한 번만 사용할 수 있습니다.")
}

func (s *server) issueOwnInstall(w http.ResponseWriter, r *http.Request, user principal) {
	s.issueInstall(w, r, user, user.Username)
}

func (s *server) issueUserInstall(w http.ResponseWriter, r *http.Request, user principal) {
	s.issueInstall(w, r, user, r.PostForm.Get("username"))
}

func (s *server) revokeLaptop(w http.ResponseWriter, r *http.Request, user principal) {
	id := r.PostForm.Get("id")
	err := s.store.edit(func(c *catalog) error {
		l, ok := c.Laptops[id]
		if !ok || (!user.Admin && l.Owner != user.Username) {
			return formError("연결된 노트북을 찾을 수 없습니다.")
		}
		delete(c.Laptops, id)
		return nil
	})
	s.finish(w, r, user, err, "노트북 연결을 해제했습니다. SSH 전달 권한도 철회됩니다.")
}

func laptopViews(c catalog, viewer account) []laptopView {
	var result []laptopView
	for id, l := range c.Laptops {
		if !viewer.Admin && l.Owner != viewer.Username {
			continue
		}
		seen := "—"
		if !l.LastSeen.IsZero() {
			seen = l.LastSeen.Format("2006-01-02 15:04")
		}
		result = append(result, laptopView{ID: id, Owner: l.Owner, Name: l.Name, Created: l.Created.Format("2006-01-02 15:04"), LastSeen: seen})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Owner != result[j].Owner {
			return result[i].Owner < result[j].Owner
		}
		return result[i].Created < result[j].Created
	})
	return result
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func apiError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, link.Error{Error: message})
}

// assignment lists the devices a laptop may forward to, with profile names
// matching the dashboard's connection commands.
func (s *server) assignment(ctx context.Context, username string) (link.Assignment, error) {
	info, err := s.sshdInfo()
	if err != nil {
		return link.Assignment{}, err
	}
	avds, err := s.host.List(ctx)
	if err != nil && !errors.Is(err, host.ErrUnavailable) {
		return link.Assignment{}, errors.New("호스트의 AVD 목록을 읽지 못했습니다.")
	}
	c, err := s.store.view()
	if err != nil {
		return link.Assignment{}, err
	}
	result := link.Assignment{User: username, SSH: info, Devices: []link.Device{}}
	if c.Users[username].Disabled {
		return result, nil
	}
	for _, avd := range avds {
		if c.AVDOwners[avd.Name] == username && avd.ADBPort != 0 && !c.Jobs[avd.Name].Running {
			result.Devices = append(result.Devices, link.Device{Name: avd.Name, Kind: string(profile.AVD), Host: "127.0.0.1", Port: avd.ADBPort})
		}
	}
	for name, p := range c.Phones {
		if p.Owner == username {
			result.Devices = append(result.Devices, link.Device{Name: name, Kind: string(profile.Phone), Host: p.IP, Port: p.Port})
		}
	}
	sort.Slice(result.Devices, func(i, j int) bool {
		left, right := result.Devices[i], result.Devices[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		return left.Name < right.Name
	})
	used := make(map[string]bool)
	for i, d := range result.Devices {
		name := profile.DeviceName(profile.Kind(d.Kind), d.Name)
		for n := 2; used[name] || profile.ValidateName(name) != nil; n++ {
			suffix := fmt.Sprintf("-%d", n)
			base := profile.DeviceName(profile.Kind(d.Kind), d.Name)
			name = base[:min(len(base), 32-len(suffix))] + suffix
		}
		used[name] = true
		result.Devices[i].Profile = name
	}
	return result, nil
}

func readJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		apiError(w, http.StatusUnsupportedMediaType, "JSON 요청이 필요합니다.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 24<<10)
	if err := json.NewDecoder(r.Body).Decode(value); err != nil {
		apiError(w, http.StatusBadRequest, "요청을 읽을 수 없습니다.")
		return false
	}
	return true
}

func (s *server) apiJoin(w http.ResponseWriter, r *http.Request) {
	var req link.JoinRequest
	if !readJSON(w, r, &req) {
		return
	}
	if !s.sshdConfigured() {
		apiError(w, http.StatusServiceUnavailable, s.installHelp())
		return
	}
	tokenID, tokenHash, ok := splitSecret(req.Token)
	if !ok {
		apiError(w, http.StatusUnauthorized, "설치 토큰이 올바르지 않습니다.")
		return
	}
	sshKey, _, _, rest, err := ssh.ParseAuthorizedKey([]byte(req.SSHKey))
	if err != nil || len(rest) != 0 || sshKey.Type() != ssh.KeyAlgoED25519 {
		apiError(w, http.StatusBadRequest, "Ed25519 SSH 공개 키 한 개가 필요합니다.")
		return
	}
	keyLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshKey)))
	adbKey := ""
	if strings.TrimSpace(req.ADBKey) != "" {
		if adbKey, err = normalizeKey(req.ADBKey); err != nil {
			apiError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	name := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.ToValidUTF8(strings.TrimSpace(req.Name), ""))
	if utf8.RuneCountInString(name) > 64 {
		name = string([]rune(name)[:64])
	}
	if name == "" {
		name = "노트북"
	}
	laptopID, credential, secret := newSecret()
	var owner string
	err = s.store.edit(func(c *catalog) error {
		t, found := c.Installs[tokenID]
		if !found || subtle.ConstantTimeCompare(t.Secret, tokenHash) != 1 {
			return formError("설치 토큰이 올바르지 않거나 이미 사용되었습니다. 웹 콘솔에서 새 설치 명령을 만드세요.")
		}
		delete(c.Installs, tokenID)
		a, ok := c.Users[t.Owner]
		if !time.Now().Before(t.Expires) || !ok || a.Disabled {
			return formError("설치 토큰이 만료되었습니다. 웹 콘솔에서 새 설치 명령을 만드세요.")
		}
		for id, l := range c.Laptops {
			if l.SSHKey != keyLine {
				continue
			}
			if l.Owner != t.Owner {
				return formError("이 SSH 키는 다른 사용자의 노트북에 등록되어 있습니다.")
			}
			delete(c.Laptops, id) // Re-running the installer replaces the previous link.
		}
		now := time.Now()
		c.Laptops[laptopID] = laptop{Owner: t.Owner, Name: name, Secret: secret, SSHKey: keyLine, Created: now, LastSeen: now}
		if adbKey != "" {
			a.ADBKey = adbKey
			c.Users[t.Owner] = a
		}
		owner = t.Owner
		return nil
	})
	var issue formError
	if errors.As(err, &issue) {
		apiError(w, http.StatusUnauthorized, issue.Error())
		return
	}
	if err != nil {
		s.logger.Printf("노트북 연결 저장 실패: %v", err)
		apiError(w, http.StatusInternalServerError, "웹 데이터를 처리하지 못했습니다.")
		return
	}
	s.syncKeys()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	a, err := s.assignment(ctx, owner)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	s.logger.Printf("%s 사용자의 노트북 %q을(를) 연결했습니다.", owner, name)
	writeJSON(w, http.StatusOK, link.JoinResponse{Credential: credential, Laptop: laptopID, Assignment: a})
}

// laptopAuth authenticates the agent's bearer credential.
func (s *server) laptopAuth(w http.ResponseWriter, r *http.Request) (string, laptop, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	id, hash, valid := splitSecret(token)
	if !ok || !valid {
		apiError(w, http.StatusUnauthorized, "노트북 인증 정보가 필요합니다.")
		return "", laptop{}, false
	}
	c, err := s.store.view()
	if err != nil {
		apiError(w, http.StatusInternalServerError, "웹 데이터를 처리하지 못했습니다.")
		return "", laptop{}, false
	}
	l, found := c.Laptops[id]
	if !found || subtle.ConstantTimeCompare(l.Secret, hash) != 1 || c.Users[l.Owner].Disabled {
		apiError(w, http.StatusUnauthorized, "노트북 연결이 해제되었습니다.")
		return "", laptop{}, false
	}
	return id, l, true
}

func (s *server) apiDevices(w http.ResponseWriter, r *http.Request) {
	id, l, ok := s.laptopAuth(w, r)
	if !ok {
		return
	}
	if time.Since(l.LastSeen) > time.Minute {
		err := s.store.edit(func(c *catalog) error {
			if current, ok := c.Laptops[id]; ok {
				current.LastSeen = time.Now()
				c.Laptops[id] = current
			}
			return nil
		})
		if err != nil {
			s.logger.Printf("노트북 접속 시각 저장 실패: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	a, err := s.assignment(ctx, l.Owner)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *server) apiLeave(w http.ResponseWriter, r *http.Request) {
	id, l, ok := s.laptopAuth(w, r)
	if !ok {
		return
	}
	if err := s.store.edit(func(c *catalog) error {
		delete(c.Laptops, id)
		return nil
	}); err != nil {
		apiError(w, http.StatusInternalServerError, "웹 데이터를 처리하지 못했습니다.")
		return
	}
	s.syncKeys()
	s.logger.Printf("%s 사용자의 노트북 %q 연결을 해제했습니다.", l.Owner, l.Name)
	writeJSON(w, http.StatusOK, struct{}{})
}

// release locates the remote-android binary for a laptop platform. Binaries
// are read from the release directory, or the running executable is served
// when the platform matches the host.
func (s *server) release(goos, goarch string) (string, error) {
	if (goos != "darwin" && goos != "linux") || (goarch != "amd64" && goarch != "arm64") {
		return "", errors.New("지원하지 않는 OS 또는 CPU입니다. macOS와 Linux의 amd64·arm64를 지원합니다.")
	}
	path := filepath.Join(s.ReleaseDir, "remote-android_"+goos+"_"+goarch)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path, nil
	}
	if goos == runtime.GOOS && goarch == runtime.GOARCH {
		return os.Executable()
	}
	return "", fmt.Errorf("이 서버에 %s/%s용 remote-android가 없습니다. 관리자는 %s 파일을 준비하세요.", goos, goarch, path)
}

func (s *server) download(w http.ResponseWriter, r *http.Request) {
	path, err := s.release(r.URL.Query().Get("os"), r.URL.Query().Get("arch"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.Error(w, "실행 파일을 열 수 없습니다.", http.StatusInternalServerError)
		return
	}
	defer file.Close()
	if strings.HasSuffix(r.URL.Path, ".sha256") {
		hash := sha256.New()
		if _, err := io.Copy(hash, file); err != nil {
			http.Error(w, "체크섬을 계산하지 못했습니다.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, hex.EncodeToString(hash.Sum(nil)))
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="remote-android"`)
	http.ServeContent(w, r, "", time.Time{}, file)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// installScript serves a POSIX sh installer. It contains no secrets: the
// one-time token is passed as an argument by the copied command.
func (s *server) installScript(w http.ResponseWriter, r *http.Request) {
	if s.PublicURL == "" {
		http.Error(w, "웹 콘솔에 --public-url 또는 Tailscale --listen 주소가 설정되지 않았습니다.", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, strings.ReplaceAll(installSh, "@BASE_URL@", shellQuote(s.PublicURL)))
}

const installSh = `#!/bin/sh
# DroidPier 노트북 설치 스크립트: remote-android를 내려받고 웹 콘솔에 연결합니다.
set -eu
base_url=@BASE_URL@
if [ "$#" -lt 1 ]; then
	echo "사용법: curl -fsSL $base_url/install.sh | sh -s -- <설치 토큰>" >&2
	exit 2
fi
token=$1
shift
case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) echo "지원하지 않는 OS입니다: $(uname -s). macOS 또는 Linux에서 실행하세요." >&2; exit 1 ;;
esac
case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) echo "지원하지 않는 CPU입니다: $(uname -m)" >&2; exit 1 ;;
esac
bin_dir=${DROIDPIER_BIN_DIR:-"$HOME/.local/bin"}
mkdir -p "$bin_dir"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
echo "remote-android ($os/$arch) 내려받는 중: $base_url"
curl -fsSL -o "$tmp/remote-android" "$base_url/download/remote-android?os=$os&arch=$arch"
expected=$(curl -fsSL "$base_url/download/remote-android.sha256?os=$os&arch=$arch")
if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$tmp/remote-android" | cut -d ' ' -f 1)
else
	actual=$(shasum -a 256 "$tmp/remote-android" | cut -d ' ' -f 1)
fi
if [ "$actual" != "$expected" ]; then
	echo "체크섬이 일치하지 않습니다. 설치를 중단합니다." >&2
	exit 1
fi
chmod 755 "$tmp/remote-android"
mv -f "$tmp/remote-android" "$bin_dir/remote-android"
echo "설치됨: $bin_dir/remote-android"
"$bin_dir/remote-android" join "$base_url" "$token" "$@"
case ":$PATH:" in
	*":$bin_dir:"*) ;;
	*) echo "터미널에서 remote-android를 바로 쓰려면 PATH에 추가하세요: export PATH=\"$bin_dir:\$PATH\"" ;;
esac
`
