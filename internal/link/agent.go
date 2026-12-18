package link

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"droidpier/internal/client"
	"droidpier/internal/profile"
)

const refreshInterval = 30 * time.Second

type prefixWriter struct {
	mu      *sync.Mutex
	out     io.Writer
	prefix  string
	pending []byte
}

func (w *prefixWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = append(w.pending, p...)
	for {
		i := -1
		for j, b := range w.pending {
			if b == '\n' {
				i = j
				break
			}
		}
		if i < 0 {
			break
		}
		fmt.Fprintf(w.out, "%s %s%s\n", time.Now().Format("2006-01-02 15:04:05"), w.prefix, w.pending[:i])
		w.pending = w.pending[i+1:]
	}
	return len(p), nil
}

// session keeps one device connected. Fields below mu are shared with the
// control channel.
type session struct {
	profile profile.Profile
	cancel  context.CancelFunc
	done    chan struct{}
	wake    chan struct{}

	mu        sync.Mutex
	paused    bool
	mode      string
	connected bool
	serial    string
	message   string
	attempt   context.CancelFunc
}

func (s *session) status() AgentDevice {
	s.mu.Lock()
	defer s.mu.Unlock()
	return AgentDevice{Name: s.profile.DeviceName(), Profile: s.profile.Name, Connected: s.connected,
		Paused: s.paused, Serial: s.serial, Mode: s.mode, Message: s.message}
}

// AgentOptions configures the background agent.
type AgentOptions struct {
	// Mode is how AVDs appear locally: client.ModeEmulator (default) or client.ModeDevice.
	Mode string
}

type agent struct {
	paths    paths
	store    profile.Store
	state    state
	options  AgentOptions
	mu       sync.Mutex // Serializes log lines.
	out      io.Writer
	log      io.Writer
	smu      sync.Mutex // Guards sessions.
	sessions map[string]*session
}

// RunAgent keeps every assigned device connected and follows assignment
// changes from the web console until ctx is cancelled or the link is revoked.
func RunAgent(ctx context.Context, out io.Writer, options AgentOptions) error {
	if options.Mode == "" {
		options.Mode = client.ModeEmulator
	}
	if options.Mode != client.ModeEmulator && options.Mode != client.ModeDevice {
		return errors.New("--as must be emulator or device")
	}
	p, err := localPaths()
	if err != nil {
		return err
	}
	st, err := loadState(p)
	if errors.Is(err, errNotLinked) {
		// A successful exit keeps launchd, systemd and Task Scheduler from restarting a removed link.
		fmt.Fprintln(out, err)
		return nil
	}
	if err != nil {
		return err
	}
	store, err := profile.Open()
	if err != nil {
		return err
	}
	ln, err := listenControl(p)
	if err != nil {
		return err
	}
	a := &agent{paths: p, store: store, state: st, options: options, out: out, sessions: make(map[string]*session)}
	a.log = a.writer("")
	controlCtx, stopControl := context.WithCancel(ctx)
	defer stopControl()
	go serveControl(controlCtx, ln, a.control)
	defer os.Remove(socketPath(p))
	fmt.Fprintf(a.log, "Agent started for %s on %s (AVDs as %s).\n", st.User, st.URL, options.Mode)
	defer a.stopAll()
	if profiles, err := store.List(); err == nil {
		// Reconnect known devices even while the web console is unreachable.
		var managed []profile.Profile
		for _, pr := range profiles {
			if pr.Managed {
				managed = append(managed, pr)
			}
		}
		a.reconcile(ctx, managed)
	}
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	failures := 0
	for {
		err := a.refresh(ctx)
		switch {
		case errors.Is(err, ErrRevoked):
			if next, loadErr := loadState(p); loadErr == nil && next.Credential != a.state.Credential {
				fmt.Fprintln(a.log, "The laptop was relinked; using the new credential.")
				a.state = next
				continue
			}
			a.stopAll()
			_, _ = store.SyncManaged(nil)
			_ = os.Remove(p.state)
			fmt.Fprintf(a.log, "%v. Run `remote-android leave` to remove the background agent.\n", ErrRevoked)
			return nil
		case err != nil:
			failures++
			if failures == 1 || failures%10 == 0 {
				fmt.Fprintf(a.log, "Could not refresh assignments (keeping current connections): %v\n", err)
			}
		default:
			failures = 0
		}
		select {
		case <-ctx.Done():
			fmt.Fprintln(a.log, "Agent stopping.")
			return nil
		case <-ticker.C:
		}
	}
}

func (a *agent) writer(prefix string) io.Writer {
	return &prefixWriter{mu: &a.mu, out: a.out, prefix: prefix}
}

func (a *agent) refresh(ctx context.Context) error {
	var assignment Assignment
	if err := call(ctx, "GET", a.state.URL, "/api/devices", a.state.Credential, nil, &assignment); err != nil {
		return err
	}
	profiles, _, err := apply(assignment, a.paths, a.store)
	if err != nil {
		return err
	}
	a.reconcile(ctx, profiles)
	return nil
}

func (a *agent) reconcile(ctx context.Context, profiles []profile.Profile) {
	wanted := make(map[string]profile.Profile)
	for _, pr := range profiles {
		wanted[pr.Name] = pr
	}
	a.smu.Lock()
	defer a.smu.Unlock()
	for name, s := range a.sessions {
		if pr, ok := wanted[name]; !ok || pr != s.profile {
			fmt.Fprintf(a.log, "Device %s was unassigned or changed; disconnecting.\n", name)
			s.cancel()
			<-s.done
			delete(a.sessions, name)
		}
	}
	for name, pr := range wanted {
		if _, ok := a.sessions[name]; ok {
			continue
		}
		sessionCtx, cancel := context.WithCancel(ctx)
		s := &session{profile: pr, cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1), mode: a.options.Mode}
		a.sessions[name] = s
		go func() {
			defer close(s.done)
			a.keepConnected(sessionCtx, s)
		}()
	}
}

func (a *agent) stopAll() {
	a.smu.Lock()
	defer a.smu.Unlock()
	for name, s := range a.sessions {
		s.cancel()
		<-s.done
		delete(a.sessions, name)
	}
}

// find matches a device by its server name or profile name.
func (a *agent) find(name string) *session {
	a.smu.Lock()
	defer a.smu.Unlock()
	for profileName, s := range a.sessions {
		if profileName == name || s.profile.DeviceName() == name {
			return s
		}
	}
	return nil
}

func (a *agent) statuses() []AgentDevice {
	a.smu.Lock()
	defer a.smu.Unlock()
	result := make([]AgentDevice, 0, len(a.sessions))
	for _, s := range a.sessions {
		result = append(result, s.status())
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func (a *agent) control(req controlRequest) controlResponse {
	switch req.Op {
	case "status":
		return controlResponse{OK: true, Devices: a.statuses()}
	case "connect", "disconnect":
	default:
		return controlResponse{Error: "unknown operation", Code: "invalid"}
	}
	if req.Mode != "" && req.Mode != client.ModeEmulator && req.Mode != client.ModeDevice {
		return controlResponse{Error: "mode must be emulator or device", Code: "invalid"}
	}
	s := a.find(req.Device)
	if s == nil {
		return controlResponse{Error: fmt.Sprintf("device %q is not assigned to this laptop", req.Device), Code: "not_found"}
	}
	s.mu.Lock()
	restart := false
	if req.Op == "disconnect" {
		s.paused = true
		restart = true
	} else {
		if req.Mode != "" && req.Mode != s.mode {
			s.mode = req.Mode
			restart = true
		}
		restart = restart || !s.connected
		s.paused = false
	}
	attempt := s.attempt
	s.mu.Unlock()
	if restart && attempt != nil {
		attempt()
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	fmt.Fprintf(a.log, "Device %s: %s requested.\n", s.profile.Name, req.Op)
	return controlResponse{OK: true, Devices: []AgentDevice{s.status()}}
}

func localPortOf(serial string) int {
	if port, ok := strings.CutPrefix(serial, "emulator-"); ok {
		n, _ := strconv.Atoi(port)
		return n
	}
	if _, port, err := net.SplitHostPort(serial); err == nil {
		n, _ := strconv.Atoi(port)
		return n
	}
	return 0
}

func (a *agent) keepConnected(ctx context.Context, s *session) {
	pr := s.profile
	out := a.writer(pr.Name + ": ")
	backoff := 2 * time.Second
	ports := map[string]int{}
	for ctx.Err() == nil {
		s.mu.Lock()
		paused, mode := s.paused, s.mode
		s.mu.Unlock()
		if paused {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				backoff = 2 * time.Second
				continue
			}
		}
		attemptCtx, cancelAttempt := context.WithCancel(ctx)
		s.mu.Lock()
		s.attempt = cancelAttempt
		s.mu.Unlock()
		started := time.Now()
		unlock, err := a.store.LockConnection(pr.Name)
		if err == nil {
			err = client.Connect(attemptCtx, pr, client.Options{
				ADBPath:   a.state.ADB,
				LocalPort: ports[mode],
				Mode:      mode,
				Connected: func(serial string) {
					ports[mode] = localPortOf(serial)
					s.mu.Lock()
					s.connected, s.serial, s.message = true, serial, ""
					s.mu.Unlock()
				},
			}, out, out)
			_ = unlock()
		}
		cancelAttempt()
		s.mu.Lock()
		s.connected, s.serial, s.attempt = false, "", nil
		if err != nil {
			s.message = err.Error()
		}
		requested := s.paused || s.mode != mode
		s.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if requested {
			continue
		}
		if err != nil {
			fmt.Fprintf(out, "Connection failed: %v\n", err)
		}
		if time.Since(started) > 2*time.Minute {
			backoff = 2 * time.Second
		}
		fmt.Fprintf(out, "Reconnecting in %s.\n", backoff)
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
			backoff = 2 * time.Second
			continue
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, time.Minute)
	}
}
