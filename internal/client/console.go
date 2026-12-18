package client

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// consoleProxy serves a local emulator console for a remote AVD. Local tools
// (Android Studio, `adb emu`) authenticate with the user's own
// ~/.emulator_console_auth_token; the proxy authenticates to the remote
// console with the AVD's token and only forwards an allowlist of commands.
type consoleProxy struct {
	localToken  string // Empty means local clients need no auth.
	tokenPath   string
	name        string // Answers `avd name` when there is no remote console.
	dialRemote  func(context.Context) (net.Conn, error)
	remoteToken string
}

const consoleBlocked = "KO: blocked by DroidPier: start and stop the AVD from the web console or `remote-android device start|stop` so its service and snapshots stay consistent"

// consoleRule reports whether a command may be forwarded. Matching uses the
// first words of the command, so `geo fix 1 2` matches {"geo"}.
var (
	consoleAllowed = [][]string{
		{"ping"}, {"help"}, {"help-verbose"},
		{"avd", "name"}, {"avd", "id"}, {"avd", "status"}, {"avd", "heartbeat"}, {"avd", "windowtype"},
		{"rotate"}, {"geo"}, {"event"}, {"sensor"}, {"power"}, {"finger"}, {"sms"}, {"gsm"},
		{"network", "status"}, {"redir", "list"},
	}
	consoleLifecycle = [][]string{
		{"kill"}, {"restart"}, {"crash"}, {"crash-on-exit"}, {"qemu"},
		{"avd", "stop"}, {"avd", "start"}, {"avd", "pause"}, {"avd", "snapshot"}, {"avd", "bugreport"},
	}
)

func matches(words []string, rules [][]string) bool {
	for _, rule := range rules {
		if len(words) >= len(rule) {
			ok := true
			for i := range rule {
				ok = ok && words[i] == rule[i]
			}
			if ok {
				return true
			}
		}
	}
	return false
}

// consoleVerdict returns "" for a forwardable command or the KO reply.
func consoleVerdict(command string) string {
	words := strings.Fields(strings.ToLower(command))
	switch {
	case len(words) == 0:
		return "KO: empty command"
	case matches(words, consoleLifecycle):
		return consoleBlocked
	case len(words) >= 2 && words[0] == "avd" && (words[1] == "discoverypath" || words[1] == "path"):
		return "KO: not available for a remote AVD managed by DroidPier"
	case matches(words, consoleAllowed):
		return ""
	default:
		return "KO: command not allowed through DroidPier"
	}
}

// localConsoleToken reads the token local tools send with `auth`.
func localConsoleToken() (token, path string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	path = filepath.Join(home, ".emulator_console_auth_token")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", path
	}
	return strings.TrimSpace(string(data)), path
}

type consoleConn struct {
	r *bufio.Reader
	w io.Writer
}

func (c consoleConn) line() (string, error) {
	line, err := c.r.ReadString('\n')
	if len(line) > 4096 {
		return "", errors.New("console line too long")
	}
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (c consoleConn) send(lines ...string) error {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\r\n")
	}
	_, err := io.WriteString(c.w, b.String())
	return err
}

func (p *consoleProxy) serve(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	client := consoleConn{r: bufio.NewReaderSize(conn, 4096), w: conn}
	authenticated := p.localToken == ""
	if authenticated {
		_ = client.send("Android Console: type 'help' for a list of commands", "OK")
	} else {
		_ = client.send("Android Console: Authentication required",
			"Android Console: type 'auth <auth_token>' to authenticate",
			"Android Console: you can find your <auth_token> in ", "'"+p.tokenPath+"'", "OK")
	}
	var remote *remoteConsole
	defer func() {
		if remote != nil {
			remote.close()
		}
	}()
	for ctx.Err() == nil {
		command, err := client.line()
		if err != nil {
			return
		}
		command = strings.TrimSpace(command)
		words := strings.Fields(strings.ToLower(command))
		if len(words) == 0 {
			continue
		}
		switch {
		case words[0] == "quit" || words[0] == "exit":
			return
		case words[0] == "auth":
			token := strings.TrimSpace(command[len("auth"):])
			if authenticated && p.localToken == "" {
				_ = client.send("OK")
			} else if token == p.localToken {
				authenticated = true
				_ = client.send("Android Console: type 'help' for a list of commands", "OK")
			} else {
				_ = client.send("KO: authentication token does not match " + p.tokenPath)
			}
			continue
		case !authenticated:
			_ = client.send("KO: unknown command, try 'help'")
			continue
		}
		if reply := consoleVerdict(command); reply != "" {
			_ = client.send(reply)
			continue
		}
		if p.dialRemote == nil {
			_ = client.send(p.localReply(words)...)
			continue
		}
		if remote == nil {
			if remote, err = p.openRemote(ctx); err != nil {
				// Answer identity queries locally so tools can still label the device.
				reply := p.localReply(words)
				if strings.HasPrefix(reply[0], "KO") {
					reply = []string{"KO: remote console unavailable: " + printable(err.Error())}
				}
				_ = client.send(reply...)
				continue
			}
		}
		lines, err := remote.do(command)
		if err != nil {
			_ = client.send("KO: remote console: " + printable(err.Error()))
			remote.close()
			remote = nil
			continue
		}
		_ = client.send(lines...)
	}
}

// localReply answers the few commands that make sense without a remote console.
func (p *consoleProxy) localReply(words []string) []string {
	switch {
	case words[0] == "ping":
		return []string{"I am alive!", "OK"}
	case len(words) >= 2 && words[0] == "avd" && words[1] == "name":
		return []string{p.name, "OK"}
	case words[0] == "help":
		return []string{"Android console commands available through DroidPier:", "    ping", "    avd name", "OK"}
	default:
		return []string{"KO: remote console unavailable for this AVD"}
	}
}

type remoteConsole struct {
	conn net.Conn
	consoleConn
}

func (r *remoteConsole) close() { _ = r.conn.Close() }

// read collects lines until the console's terminating OK or KO line.
func (r *remoteConsole) read() ([]string, error) {
	var lines []string
	for {
		_ = r.conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		line, err := r.line()
		if err != nil {
			return nil, err
		}
		lines = append(lines, line)
		if line == "OK" || strings.HasPrefix(line, "KO") {
			return lines, nil
		}
		if len(lines) > 2000 {
			return nil, errors.New("console response too long")
		}
	}
}

func (r *remoteConsole) do(command string) ([]string, error) {
	_ = r.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := r.send(command); err != nil {
		return nil, err
	}
	return r.read()
}

func (p *consoleProxy) openRemote(ctx context.Context) (*remoteConsole, error) {
	dial, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := p.dialRemote(dial)
	if err != nil {
		return nil, err
	}
	r := &remoteConsole{conn: conn, consoleConn: consoleConn{r: bufio.NewReaderSize(conn, 4096), w: conn}}
	banner, err := r.read()
	if err != nil {
		r.close()
		return nil, err
	}
	if strings.Contains(strings.Join(banner, "\n"), "Authentication required") {
		lines, err := r.do("auth " + p.remoteToken)
		if err != nil {
			r.close()
			return nil, err
		}
		if last := lines[len(lines)-1]; last != "OK" {
			r.close()
			return nil, fmt.Errorf("remote authentication failed")
		}
	}
	return r, nil
}
