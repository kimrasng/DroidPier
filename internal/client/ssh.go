package client

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"droidpier/internal/profile"
)

var sshOptions = []string{
	"-N", "-T",
	"-o", "BatchMode=yes",
	"-o", "StrictHostKeyChecking=yes",
	"-o", "ConnectTimeout=10",
	"-o", "ServerAliveInterval=10",
	"-o", "ServerAliveCountMax=2",
	"-o", "ExitOnForwardFailure=yes",
	"-o", "IgnoreUnknown=ForkAfterAuthentication",
	"-o", "ForkAfterAuthentication=no",
	"-o", "ControlMaster=no",
	"-o", "ControlPath=none",
	"-o", "ClearAllForwardings=no",
	"-o", "GatewayPorts=no",
	"-o", "ForwardAgent=no",
	"-o", "ForwardX11=no",
	"-o", "PermitLocalCommand=no",
	"-o", "Tunnel=no",
}

type sshClient struct {
	path    string
	target  string
	options []string
}

// sshPath quotes a file path for an OpenSSH option value. OpenSSH expands %
// tokens, splits unquoted known_hosts values on spaces and treats backslashes
// as escapes, so Windows paths use forward slashes, which it also accepts.
func sshPath(path, goos string) string {
	if goos == "windows" {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	return `"` + strings.ReplaceAll(path, "%", "%%") + `"`
}

// profileOptions pins a web-linked profile to its dedicated key, port and
// known_hosts file, independent of the user's ~/.ssh/config.
func profileOptions(p profile.Profile, goos string) []string {
	if p.Identity == "" {
		return nil
	}
	knownHosts := sshPath(p.KnownHosts, goos)
	options := []string{
		"-F", "none",
		"-o", "IdentityFile=" + sshPath(p.Identity, goos),
		"-o", "IdentitiesOnly=yes",
		"-o", "IdentityAgent=none",
		"-o", "UserKnownHostsFile=" + knownHosts,
		// Older Windows OpenSSH releases do not accept "none" here.
		"-o", "GlobalKnownHostsFile=" + knownHosts,
		"-o", "CheckHostIP=no",
		"-o", "UpdateHostKeys=no",
		"-o", "PasswordAuthentication=no",
		"-o", "KbdInteractiveAuthentication=no",
	}
	if p.SSHPort != 0 {
		options = append(options, "-p", strconv.Itoa(p.SSHPort))
	}
	return options
}

// findSSH prefers the OpenSSH client bundled with Windows over other ssh
// commands on PATH, such as Git for Windows' MSYS build.
func findSSH() (string, error) {
	if runtime.GOOS == "windows" {
		if root := os.Getenv("SystemRoot"); root != "" {
			if path, err := exec.LookPath(filepath.Join(root, "System32", "OpenSSH", "ssh.exe")); err == nil {
				return path, nil
			}
		}
		if path, err := exec.LookPath("ssh"); err == nil {
			return path, nil
		}
		return "", fmt.Errorf("Windows OpenSSH client not found; install it from an administrator PowerShell: Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0")
	}
	path, err := exec.LookPath("ssh")
	if err != nil {
		return "", fmt.Errorf("OpenSSH client not found; install the native ssh command")
	}
	return path, nil
}

func openSSH(ctx context.Context, p profile.Profile) (sshClient, error) {
	path, err := findSSH()
	if err != nil {
		return sshClient{}, err
	}
	target := p.SSH
	client := sshClient{path: path, target: target, options: append(slices.Clone(sshOptions), profileOptions(p, runtime.GOOS)...)}
	args := append(slices.Clone(client.options), "-G", "--", target)
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = time.Second
	output, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return sshClient{}, fmt.Errorf("read SSH configuration for %s: %s", target, printable(string(exit.Stderr)))
		}
		return sshClient{}, fmt.Errorf("read SSH configuration for %s: %w", target, err)
	}
	for line := range strings.SplitSeq(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "localforward", "remoteforward", "dynamicforward":
			return sshClient{}, fmt.Errorf("SSH target %s already configures %s; use a dedicated alias without additional forwards", target, fields[0])
		}
	}
	return client, nil
}

type tunnel struct {
	serial string
	// locals holds the loopback endpoint of each forward, in request order.
	locals []string
	cmd    *exec.Cmd
	log    *sshLog
	done   chan struct{}
	err    error // Published by closing done.
}

type forward struct {
	host string
	port int
}

func (s sshClient) openTunnel(ctx context.Context, remoteHost string, remotePort, localPort int) (*tunnel, error) {
	return s.openTunnels(ctx, []forward{{remoteHost, remotePort}}, localPort)
}

// openTunnels starts one ssh process with a local forward per destination.
func (s sshClient) openTunnels(ctx context.Context, forwards []forward, localPort int) (*tunnel, error) {
	for attempt := range 3 {
		preferred := 0
		if attempt == 0 {
			preferred = localPort
		}
		forward, err := s.startTunnel(forwards, preferred)
		if err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			forward.close()
			return nil, fmt.Errorf("opening SSH tunnel to %s: %w", s.target, ctx.Err())
		case <-forward.log.ready:
			select {
			case <-forward.done:
				return nil, forward.exitError(s.target)
			default:
				return forward, nil
			}
		case <-forward.done:
			_, occupied := forward.log.diagnostic()
			if !occupied {
				return nil, forward.exitError(s.target)
			}
		}
	}
	return nil, fmt.Errorf("could not bind a local SSH port after three attempts")
}

func (s sshClient) startTunnel(forwards []forward, localPort int) (*tunnel, error) {
	args := append(slices.Clone(s.options), "-o", "LogLevel=DEBUG1")
	var locals []string
	for i, f := range forwards {
		preferred := 0
		if i == 0 {
			preferred = localPort
		}
		listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(preferred)))
		if err != nil && preferred != 0 {
			listener, err = net.Listen("tcp4", "127.0.0.1:0")
		}
		if err != nil {
			return nil, fmt.Errorf("choose a loopback port: %w", err)
		}
		local := listener.Addr().String()
		if err := listener.Close(); err != nil {
			return nil, fmt.Errorf("release temporary loopback listener: %w", err)
		}
		locals = append(locals, local)
		args = append(args, "-L", local+":"+net.JoinHostPort(f.host, strconv.Itoa(f.port)))
	}
	serial := locals[0]
	args = append(args, "--", s.target)
	cmd := exec.Command(s.path, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = 2 * time.Second
	log := &sshLog{localEndpoint: serial, extra: locals[1:], ready: make(chan struct{})}
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start OpenSSH: %w", err)
	}
	t := &tunnel{serial: serial, locals: locals, cmd: cmd, log: log, done: make(chan struct{})}
	go func() {
		t.err = cmd.Wait()
		close(t.done)
	}()
	return t, nil
}

func (t *tunnel) close() {
	select {
	case <-t.done:
		return
	default:
		_ = t.cmd.Process.Kill()
		<-t.done
	}
}

func (t *tunnel) exitError(target string) error {
	diagnostic, _ := t.log.diagnostic()
	switch {
	case strings.Contains(diagnostic, "Host key verification failed") ||
		strings.Contains(diagnostic, "REMOTE HOST IDENTIFICATION HAS CHANGED"):
		return fmt.Errorf("SSH host key verification failed for %s; verify the server fingerprint and your known_hosts entry", target)
	case strings.Contains(diagnostic, "Permission denied"):
		return fmt.Errorf("SSH authentication or forwarding failed for %s; check your key, SSH agent and server permissions: %s", target, diagnostic)
	case diagnostic != "":
		return fmt.Errorf("SSH tunnel to %s exited: %s", target, diagnostic)
	case t.err != nil:
		return fmt.Errorf("SSH tunnel to %s exited: %w", target, t.err)
	default:
		return fmt.Errorf("SSH tunnel to %s closed", target)
	}
}

type sshLog struct {
	mu            sync.Mutex
	localEndpoint string
	extra         []string // Further forwards that must also be set up.
	extraSeen     int
	ready         chan struct{}
	forwardSeen   bool
	announced     bool
	occupied      bool
	pending       string
	lastError     string
	hostKeyFailed bool
}

func (l *sshLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending += string(p)
	for {
		line, rest, ok := strings.Cut(l.pending, "\n")
		if !ok {
			break
		}
		l.pending = rest
		l.record(strings.TrimSpace(line))
	}
	if len(l.pending) > 4096 {
		l.pending = ""
	}
	return len(p), nil
}

func (l *sshLog) record(line string) {
	if strings.HasPrefix(line, "debug1: Local connections to "+l.localEndpoint+" forwarded to remote address ") {
		l.forwardSeen = true
	}
	for _, endpoint := range l.extra {
		if strings.HasPrefix(line, "debug1: Local connections to "+endpoint+" forwarded to remote address ") {
			l.extraSeen++
		}
	}
	// OpenSSH enters the client loop only after setting up local forwarding.
	// With ExitOnForwardFailure it exits instead if our listener failed to bind.
	if l.forwardSeen && l.extraSeen >= len(l.extra) && !l.announced && line == "debug1: Entering interactive session." {
		l.announced = true
		close(l.ready)
	}
	if strings.Contains(line, "Address already in use") {
		l.occupied = true
	}
	if strings.Contains(line, "REMOTE HOST IDENTIFICATION HAS CHANGED") {
		l.hostKeyFailed = true
	}
	if line != "" && !strings.HasPrefix(line, "debug") {
		l.lastError = printable(line)
	}
}

func (l *sshLog) diagnostic() (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hostKeyFailed {
		return "REMOTE HOST IDENTIFICATION HAS CHANGED", false
	}
	return l.lastError, l.occupied
}

func printable(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, strings.TrimSpace(s))
	if len(s) > 800 {
		return s[:800] + "…"
	}
	return s
}
