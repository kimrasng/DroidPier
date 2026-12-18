package client

import (
	"bufio"
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConsoleVerdict(t *testing.T) {
	for command, allowed := range map[string]bool{
		"ping": true, "avd name": true, "AVD Status": true, "geo fix 127 37": true, "rotate": true,
		"network status": true, "redir list": true, "sensor set acceleration 0:9:0": true,
		"kill": false, "avd stop": false, "avd start": false, "avd pause": false, "avd snapshot save x": false,
		"qemu monitor": false, "crash": false, "restart": false, "redir add tcp:1:2": false, "redir del tcp:1": false,
		"network delay gprs": false, "avd discoverypath": false, "": false,
	} {
		if got := consoleVerdict(command) == ""; got != allowed {
			t.Errorf("%q: allowed=%v, want %v", command, got, allowed)
		}
	}
	if !strings.HasPrefix(consoleVerdict("avd stop"), "KO: blocked by DroidPier") {
		t.Fatal("lifecycle commands need an explanatory KO")
	}
}

// fakeEmulatorConsole mimics the emulator console protocol with a token.
type fakeEmulatorConsole struct {
	addr     string
	mu       sync.Mutex
	commands []string
}

func startFakeConsole(t *testing.T, token string) *fakeEmulatorConsole {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeEmulatorConsole{addr: ln.Addr().String()}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				io.WriteString(conn, "Android Console: Authentication required\r\nAndroid Console: type 'auth <auth_token>' to authenticate\r\nOK\r\n")
				r := bufio.NewReader(conn)
				authed := false
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimSpace(line)
					f.mu.Lock()
					f.commands = append(f.commands, line)
					f.mu.Unlock()
					switch {
					case line == "auth "+token:
						authed = true
						io.WriteString(conn, "Android Console: type 'help'\r\nOK\r\n")
					case !authed:
						io.WriteString(conn, "KO: unknown command\r\n")
					case line == "avd name":
						io.WriteString(conn, "dev35\r\nOK\r\n")
					default:
						io.WriteString(conn, "OK\r\n")
					}
				}
			}()
		}
	}()
	return f
}

func (f *fakeEmulatorConsole) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.commands...)
}

type consoleClient struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func dialConsole(t *testing.T, addr string) *consoleClient {
	t.Helper()
	conn, err := net.Dial("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	return &consoleClient{t: t, conn: conn, r: bufio.NewReader(conn)}
}

// until reads lines up to the next OK or KO line.
func (c *consoleClient) until() []string {
	c.t.Helper()
	var lines []string
	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			c.t.Fatalf("read: %v (got %q)", err, lines)
		}
		line = strings.TrimRight(line, "\r\n")
		lines = append(lines, line)
		if line == "OK" || strings.HasPrefix(line, "KO") {
			return lines
		}
	}
}

func (c *consoleClient) do(command string) []string {
	c.t.Helper()
	io.WriteString(c.conn, command+"\r\n")
	return c.until()
}

func serveProxy(t *testing.T, p *consoleProxy) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.serve(context.Background(), c)
		}
	}()
	return ln.Addr().String()
}

func TestConsoleProxyAuthAndAllowlist(t *testing.T) {
	remote := startFakeConsole(t, "remote-secret")
	proxy := &consoleProxy{localToken: "local-secret", tokenPath: "/home/u/.emulator_console_auth_token", name: "dev35",
		remoteToken: "remote-secret", dialRemote: func(ctx context.Context) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", remote.addr)
		}}
	c := dialConsole(t, serveProxy(t, proxy))
	if banner := strings.Join(c.until(), "\n"); !strings.Contains(banner, "Authentication required") {
		t.Fatalf("banner: %s", banner)
	}
	if got := c.do("avd name"); !strings.HasPrefix(got[len(got)-1], "KO") {
		t.Fatalf("unauthenticated command answered: %q", got)
	}
	if got := c.do("auth remote-secret"); !strings.HasPrefix(got[0], "KO") {
		t.Fatal("the remote token must not be accepted locally")
	}
	if got := c.do("auth local-secret"); got[len(got)-1] != "OK" {
		t.Fatalf("local auth: %q", got)
	}
	// Split a command across writes to exercise line framing.
	io.WriteString(c.conn, "avd na")
	time.Sleep(20 * time.Millisecond)
	io.WriteString(c.conn, "me\r\n")
	if got := c.until(); len(got) != 2 || got[0] != "dev35" {
		t.Fatalf("avd name: %q", got)
	}
	if got := c.do("kill"); !strings.Contains(got[0], "blocked by DroidPier") {
		t.Fatalf("kill: %q", got)
	}
	if got := c.do("avd snapshot save x"); !strings.HasPrefix(got[0], "KO") {
		t.Fatalf("snapshot: %q", got)
	}
	if got := c.do("geo fix 127.0 37.5"); got[len(got)-1] != "OK" {
		t.Fatalf("geo: %q", got)
	}
	seen := strings.Join(remote.seen(), "\n")
	if !strings.Contains(seen, "auth remote-secret") || !strings.Contains(seen, "geo fix 127.0 37.5") ||
		strings.Contains(seen, "kill") || strings.Contains(seen, "snapshot") || strings.Contains(seen, "local-secret") {
		t.Fatalf("remote saw:\n%s", seen)
	}
}

func TestConsoleProxyWithoutLocalTokenOrRemote(t *testing.T) {
	proxy := &consoleProxy{name: "dev35"}
	c := dialConsole(t, serveProxy(t, proxy))
	if banner := c.until(); strings.Contains(strings.Join(banner, " "), "Authentication required") {
		t.Fatal("an empty local token file means no authentication")
	}
	if got := c.do("avd name"); got[0] != "dev35" {
		t.Fatalf("avd name: %q", got)
	}
	if got := c.do("auth anything"); got[0] != "OK" {
		t.Fatalf("auth without token: %q", got)
	}
	if got := c.do("rotate"); !strings.HasPrefix(got[0], "KO") {
		t.Fatalf("no remote console must be reported: %q", got)
	}
}

func TestEmulatorBridgeRelaysADBAndReleasesPorts(t *testing.T) {
	echo, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	dial := func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp4", echo.Addr().String())
	}
	b, err := startEmulatorBridge(0, dial, &consoleProxy{name: "dev35"})
	if err != nil {
		t.Skipf("no free emulator ports on this machine: %v", err)
	}
	port := b.consolePort()
	if b.serial != "emulator-"+strconv.Itoa(port) || port%2 != 0 || port < firstConsolePort || port > lastConsolePort {
		t.Fatalf("serial %s port %d", b.serial, port)
	}
	second, err := startEmulatorBridge(port, dial, &consoleProxy{name: "other"})
	if err == nil {
		if second.consolePort() == port {
			t.Fatal("two bridges got the same pair")
		}
		second.close()
	}
	conn, err := net.Dial("tcp4", "127.0.0.1:"+strconv.Itoa(port+1))
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(conn, "CNXN")
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "CNXN" {
		t.Fatalf("relay: %q %v", buf, err)
	}
	c := dialConsole(t, "127.0.0.1:"+strconv.Itoa(port))
	c.until()
	if got := c.do("avd name"); got[0] != "dev35" {
		t.Fatalf("console: %q", got)
	}
	b.close()
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("open relays must be closed on teardown")
	}
	for _, p := range []int{port, port + 1} {
		if c, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(p), time.Second); err == nil {
			c.Close()
			t.Fatalf("port %d still accepts connections", p)
		}
	}
}

func TestListenPairSkipsOccupiedPairs(t *testing.T) {
	held, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(lastConsolePort+1))
	if err != nil {
		t.Skip("top adb port already in use")
	}
	defer held.Close()
	console, adb, err := listenPair(lastConsolePort, nil)
	if err != nil {
		t.Skip(err)
	}
	defer console.Close()
	defer adb.Close()
	if got := console.Addr().(*net.TCPAddr).Port; got == lastConsolePort || got%2 != 0 {
		t.Fatalf("picked %d although its adb port was busy", got)
	}
}
