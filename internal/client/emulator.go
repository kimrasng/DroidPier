package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"droidpier/internal/profile"
)

// The local adb server probes 127.0.0.1:5555, 5557, … 5585 and names a
// responding port emulator-<port-1>; the console listens one port below.
// Pairs are taken from the top so locally started emulators, which count
// upward from 5554, keep finding free ports.
const (
	firstConsolePort = 5554
	lastConsolePort  = 5584
)

// emulatorBridge exposes a remote AVD as a local emulator: the adb port relays
// to the remote adbd and the console port serves a consoleProxy.
type emulatorBridge struct {
	console, adb net.Listener
	serial       string
	dialADB      func(context.Context) (net.Conn, error)
	proxy        *consoleProxy
	wg           sync.WaitGroup
	mu           sync.Mutex
	conns        map[net.Conn]struct{}
	closed       chan struct{}
}

// listenPair binds a free console/adb pair, preferring the highest. reserved
// skips ports that other bridges in this process may be about to use.
func listenPair(preferred int, reserved func(int) bool) (net.Listener, net.Listener, error) {
	candidates := make([]int, 0, 16)
	if preferred >= firstConsolePort && preferred <= lastConsolePort && preferred%2 == 0 {
		candidates = append(candidates, preferred)
	}
	for port := lastConsolePort; port >= firstConsolePort; port -= 2 {
		if port != preferred {
			candidates = append(candidates, port)
		}
	}
	for _, port := range candidates {
		if reserved != nil && reserved(port) {
			continue
		}
		console, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			continue
		}
		adb, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port+1)))
		if err != nil {
			console.Close()
			continue
		}
		// An emulator may bind only IPv6 or only one port; skip pairs in use anywhere.
		if busy("tcp6", "[::1]:"+strconv.Itoa(port)) || busy("tcp6", "[::1]:"+strconv.Itoa(port+1)) {
			console.Close()
			adb.Close()
			continue
		}
		return console, adb, nil
	}
	return nil, nil, errors.New("no free emulator port pair in 5554-5585; stop a local emulator or use --as device")
}

func busy(network, address string) bool {
	conn, err := net.DialTimeout(network, address, 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

var bridgePorts sync.Map // console port → struct{}{}, for bridges in this process.

func startEmulatorBridge(preferred int, dialADB func(context.Context) (net.Conn, error), proxy *consoleProxy) (*emulatorBridge, error) {
	console, adb, err := listenPair(preferred, func(port int) bool { _, used := bridgePorts.Load(port); return used })
	if err != nil {
		return nil, err
	}
	port := console.Addr().(*net.TCPAddr).Port
	bridgePorts.Store(port, struct{}{})
	b := &emulatorBridge{
		console: console, adb: adb, serial: "emulator-" + strconv.Itoa(port),
		dialADB: dialADB, proxy: proxy, conns: make(map[net.Conn]struct{}), closed: make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.wg.Go(func() { <-b.closed; cancel() })
	b.wg.Go(func() { b.accept(ctx, adb, b.relay) })
	b.wg.Go(func() { b.accept(ctx, console, func(ctx context.Context, c net.Conn) { proxy.serve(ctx, c) }) })
	return b, nil
}

func (b *emulatorBridge) consolePort() int { return b.console.Addr().(*net.TCPAddr).Port }

func (b *emulatorBridge) track(c net.Conn, add bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if add {
		select {
		case <-b.closed:
			return false
		default:
		}
		b.conns[c] = struct{}{}
	} else {
		delete(b.conns, c)
	}
	return true
}

func (b *emulatorBridge) accept(ctx context.Context, l net.Listener, handle func(context.Context, net.Conn)) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		if !b.track(c, true) {
			c.Close()
			return
		}
		b.wg.Go(func() {
			defer b.track(c, false)
			defer c.Close()
			handle(ctx, c)
		})
	}
}

// relay pipes one adb transport connection to the remote adbd.
func (b *emulatorBridge) relay(ctx context.Context, local net.Conn) {
	dial, cancel := context.WithTimeout(ctx, 10*time.Second)
	remote, err := b.dialADB(dial)
	cancel()
	if err != nil {
		return
	}
	if !b.track(remote, true) {
		remote.Close()
		return
	}
	defer b.track(remote, false)
	defer remote.Close()
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		if tcp, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = tcp.CloseWrite()
		}
		done <- struct{}{}
	}
	go pipe(remote, local)
	go pipe(local, remote)
	<-done
	<-done
}

// close stops listening; adb drops emulator-<port> once its port refuses
// connections. It never sends `emu kill`, which would stop the remote AVD.
func (b *emulatorBridge) close() {
	select {
	case <-b.closed:
		return
	default:
	}
	b.mu.Lock()
	close(b.closed)
	for c := range b.conns {
		c.Close()
	}
	b.mu.Unlock()
	b.console.Close()
	b.adb.Close()
	b.wg.Wait()
	bridgePorts.Delete(b.consolePort())
}

// registerEmulator asks the local adb server to attach the bridge's adb port,
// as a starting emulator does. adb only scans emulator ports when it starts.
func registerEmulator(ctx context.Context, address string, adbPort int) error {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("register with the local ADB server: %w", err)
	}
	defer conn.Close()
	request := "host:emulator:" + strconv.Itoa(adbPort)
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := fmt.Fprintf(conn, "%04x%s", len(request), request); err != nil {
		return fmt.Errorf("register with the local ADB server: %w", err)
	}
	// The server acts on the request without a reply; wait for it to read and close.
	_, _ = io.Copy(io.Discard, conn)
	return nil
}

func (b *emulatorBridge) String() string {
	return fmt.Sprintf("%s (console %d, adb %d)", b.serial, b.consolePort(), b.consolePort()+1)
}

// connectEmulator tunnels the AVD's adb and console ports and presents them as
// a local emulator, so Android Studio lists the device as emulator-55xx.
func connectEmulator(ctx context.Context, adb adbClient, ssh sshClient, p profile.Profile, options Options, out io.Writer) error {
	fmt.Fprintf(out, "ADB: %s\n", adb.path)
	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	t, err := ssh.openTunnels(startup, []forward{{"127.0.0.1", p.Port}, {"127.0.0.1", p.Port - 1}}, 0)
	cancel()
	if err != nil {
		return err
	}
	defer t.close()
	return runEmulator(ctx, adb, p, options, out, dialTCP(t.locals[0]), dialTCP(t.locals[1]), t.done, func() error { return t.exitError(p.SSH) })
}

func dialTCP(address string) func(context.Context) (net.Conn, error) {
	return func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp4", address)
	}
}

// runEmulator serves the bridge for already reachable remote adb and console
// endpoints until ctx ends or the transport closes (done).
func runEmulator(ctx context.Context, adb adbClient, p profile.Profile, options Options, out io.Writer,
	dialADB, dialConsole func(context.Context) (net.Conn, error), done <-chan struct{}, exitError func() error) error {
	localToken, tokenPath := localConsoleToken()
	proxy := &consoleProxy{localToken: localToken, tokenPath: tokenPath, name: p.DeviceName(),
		remoteToken: p.ConsoleToken, dialRemote: dialConsole}
	bridge, err := startEmulatorBridge(options.LocalPort, dialADB, proxy)
	if err != nil {
		return err
	}
	defer bridge.close()
	if err := ensureADBServer(ctx, adb); err != nil {
		return err
	}
	adbPort := bridge.consolePort() + 1
	waitCtx, cancelWait := context.WithTimeout(ctx, 30*time.Second)
	defer cancelWait()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	state, registered := "missing", time.Time{}
	for state != "device" {
		if time.Since(registered) > 3*time.Second {
			if err := registerEmulator(waitCtx, adbServerAddress, adbPort); err != nil {
				return err
			}
			registered = time.Now()
		}
		select {
		case <-done:
			return exitError()
		case <-waitCtx.Done():
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("%s did not come online (state %s); check that the AVD is running on the server", bridge.serial, state)
		case <-ticker.C:
		}
		if state, err = adb.deviceState(waitCtx, bridge.serial); err != nil && waitCtx.Err() == nil {
			return err
		}
		if state == "unauthorized" {
			return fmt.Errorf("ADB device %s is unauthorized; the AVD trusts a different ADB key (ask an administrator to re-key it)", bridge.serial)
		}
	}
	cancelWait()
	if options.Connected != nil {
		options.Connected(bridge.serial)
	}
	fmt.Fprintf(out, "Connected %s as %s (emulator %q). Select it in Android Studio. Press Ctrl+C to disconnect.\n", p.Name, bridge.serial, p.DeviceName())
	missed := 0
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintf(out, "Disconnecting %s (%s).\n", p.Name, bridge.serial)
			return nil
		case <-done:
			if ctx.Err() != nil {
				return nil
			}
			return exitError()
		case <-time.After(3 * time.Second):
		}
		check, cancel := context.WithTimeout(ctx, 2*time.Second)
		state, err := adb.deviceState(check, bridge.serial)
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		if state == "device" {
			missed = 0
			continue
		}
		// A restarted adb server forgets the emulator; register it again.
		if state == "missing" {
			_ = ensureADBServer(ctx, adb)
			_ = registerEmulator(ctx, adbServerAddress, adbPort)
		}
		if missed++; missed == 5 {
			if err != nil {
				return err
			}
			return fmt.Errorf("%s became %s; check the AVD on the server", bridge.serial, state)
		}
	}
}

func ensureADBServer(ctx context.Context, adb adbClient) error {
	running, err := adb.checkServer(ctx)
	if err != nil || running {
		return err
	}
	if output, err := adb.run(ctx, nil, "start-server"); err != nil {
		return fmt.Errorf("start the local ADB server: %s: %w", printable(output), err)
	}
	return nil
}
