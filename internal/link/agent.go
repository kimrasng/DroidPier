package link

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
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

type session struct {
	profile profile.Profile
	cancel  context.CancelFunc
	done    chan struct{}
}

type agent struct {
	paths    paths
	store    profile.Store
	state    state
	mu       sync.Mutex
	out      io.Writer
	log      io.Writer
	sessions map[string]*session
}

// RunAgent keeps every assigned device connected and follows assignment
// changes from the web console until ctx is cancelled or the link is revoked.
func RunAgent(ctx context.Context, out io.Writer) error {
	p, err := localPaths()
	if err != nil {
		return err
	}
	st, err := loadState(p)
	if err != nil {
		return err
	}
	store, err := profile.Open()
	if err != nil {
		return err
	}
	a := &agent{paths: p, store: store, state: st, out: out, sessions: make(map[string]*session)}
	a.log = a.writer("")
	fmt.Fprintf(a.log, "Agent started for %s on %s.\n", st.User, st.URL)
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
			fmt.Fprintln(a.log, ErrRevoked)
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
	if err := call(ctx, http.MethodGet, a.state.URL, "/api/devices", a.state.Credential, nil, &assignment); err != nil {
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
		s := &session{profile: pr, cancel: cancel, done: make(chan struct{})}
		a.sessions[name] = s
		go func() {
			defer close(s.done)
			a.keepConnected(sessionCtx, pr)
		}()
	}
}

func (a *agent) stopAll() {
	for name, s := range a.sessions {
		s.cancel()
		<-s.done
		delete(a.sessions, name)
	}
}

func (a *agent) keepConnected(ctx context.Context, pr profile.Profile) {
	out := a.writer(pr.Name + ": ")
	backoff := 2 * time.Second
	localPort := 0
	for ctx.Err() == nil {
		started := time.Now()
		unlock, err := a.store.LockConnection(pr.Name)
		if err == nil {
			err = client.Connect(ctx, pr, client.Options{
				ADBPath:   a.state.ADB,
				LocalPort: localPort,
				Connected: func(serial string) {
					if _, port, err := net.SplitHostPort(serial); err == nil {
						localPort, _ = strconv.Atoi(port)
					}
				},
			}, out, out)
			_ = unlock()
		}
		if ctx.Err() != nil {
			return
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
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, time.Minute)
	}
}
