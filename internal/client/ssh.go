package client

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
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

// profileOptions pins a web-linked profile to its dedicated key, port and
// known_hosts file, independent of the user's ~/.ssh/config.
func profileOptions(p profile.Profile) []string {
	if p.Identity == "" {
		return nil
	}
	// OpenSSH expands % tokens in these paths and splits unquoted known_hosts values.
	quote := func(path string) string { return `"` + strings.ReplaceAll(path, "%", "%%") + `"` }
	options := []string{
		"-F", "none",
		"-o", "IdentityFile=" + quote(p.Identity),
		"-o", "IdentitiesOnly=yes",
		"-o", "IdentityAgent=none",
		"-o", "UserKnownHostsFile=" + quote(p.KnownHosts),
		"-o", "GlobalKnownHostsFile=none",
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

func openSSH(ctx context.Context, p profile.Profile) (sshClient, error) {
	path, err := exec.LookPath("ssh")
	if err != nil {
		return sshClient{}, fmt.Errorf("OpenSSH client not found; install the native ssh command")
	}
	target := p.SSH
	client := sshClient{path: path, target: target, options: append(slices.Clone(sshOptions), profileOptions(p)...)}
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
	cmd    *exec.Cmd
	log    *sshLog
	done   chan struct{}
	err    error // Published by closing done.
}

func (s sshClient) openTunnel(ctx context.Context, remoteHost string, remotePort, localPort int) (*tunnel, error) {
	for attempt := range 3 {
		preferred := 0
		if attempt == 0 {
			preferred = localPort
		}
		forward, err := s.startTunnel(remoteHost, remotePort, preferred)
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

func (s sshClient) startTunnel(remoteHost string, remotePort, localPort int) (*tunnel, error) {
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort)))
	if err != nil && localPort != 0 {
		listener, err = net.Listen("tcp4", "127.0.0.1:0")
	}
	if err != nil {
		return nil, fmt.Errorf("choose a loopback port: %w", err)
	}
	serial := listener.Addr().String()
	if err := listener.Close(); err != nil {
		return nil, fmt.Errorf("release temporary loopback listener: %w", err)
	}

	destination := net.JoinHostPort(remoteHost, strconv.Itoa(remotePort))
	args := append(slices.Clone(s.options), "-o", "LogLevel=DEBUG1", "-L", serial+":"+destination, "--", s.target)
	cmd := exec.Command(s.path, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = 2 * time.Second
	log := &sshLog{localEndpoint: serial, ready: make(chan struct{})}
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start OpenSSH: %w", err)
	}
	t := &tunnel{serial: serial, cmd: cmd, log: log, done: make(chan struct{})}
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
	// OpenSSH enters the client loop only after setting up local forwarding.
	// With ExitOnForwardFailure it exits instead if our listener failed to bind.
	if l.forwardSeen && !l.announced && line == "debug1: Entering interactive session." {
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
