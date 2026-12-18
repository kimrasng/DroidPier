package web

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"droidpier/internal/host"
	"droidpier/internal/link"
	"golang.org/x/crypto/ssh"
)

// The restricted sshd runs as the console's own account, which also owns the
// AVDs. Its keys may only forward to the owner's assigned devices: no shell,
// no TTY and no other forwarding.
const sshdUnit = "droidpier-sshd.service"

type sshdEndpoint struct {
	Listen string `json:"listen"`
}

func sshdDir(stateDir string) string { return filepath.Join(stateDir, "sshd") }

func (s *server) sshdInfo() (link.SSH, error) {
	dir := sshdDir(s.StateDir)
	data, err := os.ReadFile(filepath.Join(dir, "sshd.json"))
	if err != nil {
		return link.SSH{}, errors.New("제한된 SSH 서버가 설정되지 않았습니다. 호스트에서 remote-android web sshd-setup을 실행하세요.")
	}
	var endpoint sshdEndpoint
	if err := json.Unmarshal(data, &endpoint); err != nil {
		return link.SSH{}, fmt.Errorf("SSH 서버 설정 읽기: %w", err)
	}
	hostIP, portText, err := net.SplitHostPort(endpoint.Listen)
	port, portErr := strconv.Atoi(portText)
	if err != nil || portErr != nil {
		return link.SSH{}, errors.New("SSH 서버 설정의 주소가 올바르지 않습니다. sshd-setup을 다시 실행하세요.")
	}
	key, err := os.ReadFile(filepath.Join(dir, "ssh_host_ed25519_key.pub"))
	if err != nil {
		return link.SSH{}, fmt.Errorf("SSH 호스트 키 읽기: %w", err)
	}
	u, err := user.Current()
	if err != nil {
		return link.SSH{}, err
	}
	return link.SSH{User: u.Username, Host: hostIP, Port: port, HostKeys: []string{strings.TrimSpace(string(key))}}, nil
}

// grantedDevices lists the forwarding destinations each enabled user may reach.
func grantedDevices(c catalog, avds []host.AVD) map[string][]string {
	result := make(map[string][]string)
	for _, avd := range avds {
		owner := c.AVDOwners[avd.Name]
		if owner != "" && avd.ADBPort != 0 && !c.Jobs[avd.Name].Running {
			// The console port (adb port - 1) lets the laptop present the AVD as an emulator.
			result[owner] = append(result[owner], net.JoinHostPort("127.0.0.1", strconv.Itoa(avd.ADBPort)),
				net.JoinHostPort("127.0.0.1", strconv.Itoa(avd.ADBPort-1)))
		}
	}
	for _, p := range c.Phones {
		if p.Owner == "" {
			continue
		}
		ip, err := netip.ParseAddr(p.IP)
		if err != nil {
			continue
		}
		// Any port on the assigned phone: pairing and reconnects use changing
		// ports. Never a wildcard on this host, which would expose local services.
		port := "*"
		if serverAddress(ip) {
			port = strconv.Itoa(p.Port)
		}
		result[p.Owner] = append(result[p.Owner], net.JoinHostPort(ip.String(), port))
	}
	for owner, a := range c.Users {
		if a.Disabled {
			delete(result, owner)
		}
	}
	for owner := range result {
		sort.Strings(result[owner])
	}
	return result
}

// serverAddress reports whether ip belongs to this host.
func serverAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsUnspecified() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return true
	}
	for _, a := range addrs {
		if prefix, err := netip.ParsePrefix(a.String()); err == nil && prefix.Addr().Unmap() == ip {
			return true
		}
	}
	return false
}

// authorizedKeys renders the restricted sshd's key file. Laptops without any
// assigned device are omitted: a key without permitopen could forward anywhere.
func authorizedKeys(c catalog, avds []host.AVD) []byte {
	granted := grantedDevices(c, avds)
	ids := make([]string, 0, len(c.Laptops))
	for id := range c.Laptops {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	b.WriteString("# remote-android 웹 콘솔이 관리합니다. 직접 수정하지 마세요.\n")
	for _, id := range ids {
		l := c.Laptops[id]
		destinations := granted[l.Owner]
		if len(destinations) == 0 {
			continue
		}
		b.WriteString("restrict,port-forwarding")
		for _, d := range destinations {
			b.WriteString(`,permitopen="` + d + `"`)
		}
		fmt.Fprintf(&b, `,command="/bin/false" %s droidpier:%s:%s`+"\n", l.SSHKey, l.Owner, id)
	}
	return []byte(b.String())
}

var permitOpen = regexp.MustCompile(`permitopen="([^"]*)"`)

func grants(content []byte) map[string]map[string]bool {
	result := make(map[string]map[string]bool)
	for line := range strings.SplitSeq(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		key := fields[1] + " " + fields[2]
		result[key] = make(map[string]bool)
		for _, match := range permitOpen.FindAllStringSubmatch(fields[0], -1) {
			result[key][match[1]] = true
		}
	}
	return result
}

// revoked reports whether any key lost a destination it could reach before.
func revoked(before, after map[string]map[string]bool) bool {
	for key, destinations := range before {
		for d := range destinations {
			if !after[key][d] {
				return true
			}
		}
	}
	return false
}

func (s *server) sshdConfigured() bool {
	_, err := os.Stat(filepath.Join(sshdDir(s.StateDir), "sshd.json"))
	return err == nil
}

// syncKeys regenerates authorized_keys. sshd evaluates permitopen when a
// connection authenticates, so shrinking permissions restarts the restricted
// sshd to end existing sessions; linked agents reconnect with the new rules.
func (s *server) syncKeys() {
	if !s.sshdConfigured() {
		return
	}
	s.keys.Lock()
	defer s.keys.Unlock()
	ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
	defer cancel()
	avds, err := s.host.List(ctx)
	if err != nil && !errors.Is(err, host.ErrUnavailable) {
		s.logger.Printf("SSH 전달 권한 갱신 보류: AVD 목록을 읽지 못했습니다: %v", err)
		return
	}
	c, err := s.store.view()
	if err != nil {
		s.logger.Printf("SSH 전달 권한 갱신 실패: %v", err)
		return
	}
	path := filepath.Join(sshdDir(s.StateDir), "authorized_keys")
	before, _ := os.ReadFile(path)
	after := authorizedKeys(c, avds)
	if bytes.Equal(before, after) {
		return
	}
	if err := writePrivate(path, after); err != nil {
		s.logger.Printf("SSH 전달 권한 파일을 쓰지 못했습니다: %v", err)
		return
	}
	if revoked(grants(before), grants(after)) {
		if err := s.restartSSHD(ctx); err != nil {
			s.logger.Printf("권한이 줄었지만 제한된 SSH 서버를 재시작하지 못했습니다. 기존 연결이 남아 있을 수 있습니다: %v", err)
			return
		}
		s.logger.Printf("철회된 SSH 전달 권한을 적용하려고 %s를 재시작했습니다.", sshdUnit)
	}
}

func (s *server) watchKeys() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		s.syncKeys()
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func writePrivate(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(0600); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func userSystemctl(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...)
	cmd.Env = os.Environ()
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		// Sessions started over SSH without a login manager may lack this.
		cmd.Env = append(cmd.Env, "XDG_RUNTIME_DIR=/run/user/"+strconv.Itoa(os.Getuid()))
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(output)), err)
	}
	return nil
}

func restartSSHD(ctx context.Context) error {
	return userSystemctl(ctx, "restart", sshdUnit)
}

// SetupSSHD writes an unprivileged OpenSSH server configuration that only
// permits key-restricted local forwarding and registers it as a user service.
func SetupSSHD(ctx context.Context, stateDir, listen, sshdPath string, out io.Writer) error {
	if runtime.GOOS != "linux" {
		return errors.New("제한된 SSH 서버 설정은 Linux 호스트에서만 지원합니다.")
	}
	if _, err := checkListen(listen, "--listen"); err != nil {
		return err
	}
	sshdPath, configPath, fingerprint, err := writeSSHDConfig(ctx, stateDir, listen, sshdPath)
	if err != nil {
		return err
	}
	conf := os.Getenv("XDG_CONFIG_HOME")
	if conf == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		conf = filepath.Join(home, ".config")
	}
	units := filepath.Join(conf, "systemd", "user")
	if err := os.MkdirAll(units, 0700); err != nil {
		return err
	}
	// Restart=always also retries while the tailnet address is not up yet at boot.
	unit := "[Unit]\nDescription=DroidPier restricted SSH (ADB forwarding only)\nAfter=network-online.target\n[Service]\nExecStart=" +
		sshdPath + " -D -e -f " + configPath + "\nRestart=always\nRestartSec=5\n[Install]\nWantedBy=default.target\n"
	if err := writePrivate(filepath.Join(units, sshdUnit), []byte(unit)); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", sshdUnit}, {"restart", sshdUnit}} {
		if err := userSystemctl(ctx, args...); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "제한된 SSH 서버: %s (%s)\n호스트 키: %s\n설정: %s\n실행 중인 web serve는 다음 동기화(최대 30초) 때 권한을 반영합니다.\n",
		listen, sshdUnit, fingerprint, configPath)
	return err
}

func writeSSHDConfig(ctx context.Context, stateDir, listen, sshdPath string) (string, string, string, error) {
	fail := func(err error) (string, string, string, error) { return "", "", "", err }
	if sshdPath == "" {
		for _, candidate := range []string{"sshd", "/usr/sbin/sshd"} {
			if path, err := exec.LookPath(candidate); err == nil {
				sshdPath = path
				break
			}
		}
	}
	if sshdPath == "" {
		return fail(errors.New("OpenSSH 서버 실행 파일(sshd)을 찾을 수 없습니다. 관리자에게 sudo apt install openssh-server 설치를 요청하세요. 시스템 SSH 서비스는 켜지 않아도 됩니다."))
	}
	sshdPath, err := filepath.Abs(sshdPath)
	if err != nil {
		return fail(err)
	}
	u, err := user.Current()
	if err != nil {
		return fail(err)
	}
	dir, err := filepath.Abs(sshdDir(stateDir))
	if err != nil {
		return fail(err)
	}
	if strings.ContainsAny(dir+sshdPath+u.Username, "\"\r\n\x00 ") {
		return fail(errors.New("SSH 서버 경로나 사용자 이름에 공백, 따옴표 또는 제어 문자가 있습니다. --state-dir을 바꾸세요."))
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fail(err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return fail(err)
	}
	keyPath := filepath.Join(dir, "ssh_host_ed25519_key")
	if _, err := os.Stat(keyPath); os.IsNotExist(err) {
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return fail(err)
		}
		block, err := ssh.MarshalPrivateKey(private, "droidpier-sshd")
		if err != nil {
			return fail(err)
		}
		key, err := ssh.NewPublicKey(public)
		if err != nil {
			return fail(err)
		}
		if err := writePrivate(keyPath, pem.EncodeToMemory(block)); err != nil {
			return fail(err)
		}
		if err := writePrivate(keyPath+".pub", ssh.MarshalAuthorizedKey(key)); err != nil {
			return fail(err)
		}
	} else if err != nil {
		return fail(err)
	}
	public, err := os.ReadFile(keyPath + ".pub")
	if err != nil {
		return fail(err)
	}
	hostKey, _, _, _, err := ssh.ParseAuthorizedKey(public)
	if err != nil {
		return fail(fmt.Errorf("SSH 호스트 키 확인: %w", err))
	}
	keysPath := filepath.Join(dir, "authorized_keys")
	if _, err := os.Stat(keysPath); os.IsNotExist(err) {
		if err := writePrivate(keysPath, []byte("# remote-android 웹 콘솔이 관리합니다. 직접 수정하지 마세요.\n")); err != nil {
			return fail(err)
		}
	}
	config := strings.Join([]string{
		"# remote-android web sshd-setup이 생성했습니다. 직접 수정하지 마세요.",
		"ListenAddress " + listen,
		"HostKey " + keyPath,
		"PidFile " + filepath.Join(dir, "sshd.pid"),
		"AuthorizedKeysFile " + keysPath,
		"AuthorizedPrincipalsFile none",
		"AllowUsers " + u.Username,
		"AuthenticationMethods publickey",
		"PubkeyAuthentication yes",
		"PasswordAuthentication no",
		"KbdInteractiveAuthentication no",
		"HostbasedAuthentication no",
		"UsePAM no",
		"PermitRootLogin no",
		"PermitTTY no",
		"PermitUserRC no",
		"PermitUserEnvironment no",
		"AllowAgentForwarding no",
		"AllowStreamLocalForwarding no",
		"AllowTcpForwarding local",
		"GatewayPorts no",
		"X11Forwarding no",
		"PermitTunnel no",
		"MaxSessions 0",
		"ForceCommand /bin/false",
		"StrictModes yes",
		"PrintMotd no",
		"PrintLastLog no",
		"LogLevel VERBOSE",
		"LoginGraceTime 20",
		"MaxAuthTries 3",
		"ClientAliveInterval 15",
		"ClientAliveCountMax 3",
		"",
	}, "\n")
	configPath := filepath.Join(dir, "sshd_config")
	if err := writePrivate(configPath, []byte(config)); err != nil {
		return fail(err)
	}
	check, cancel := context.WithTimeout(ctx, 10*time.Second)
	output, err := exec.CommandContext(check, sshdPath, "-t", "-f", configPath).CombinedOutput()
	cancel()
	if err != nil {
		return fail(fmt.Errorf("sshd 설정 검사 실패: %s: %w", strings.TrimSpace(string(output)), err))
	}
	endpoint, err := json.Marshal(sshdEndpoint{Listen: listen})
	if err != nil {
		return fail(err)
	}
	if err := writePrivate(filepath.Join(dir, "sshd.json"), append(endpoint, '\n')); err != nil {
		return fail(err)
	}
	return sshdPath, configPath, ssh.FingerprintSHA256(hostKey), nil
}
