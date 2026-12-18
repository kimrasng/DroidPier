package link

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"droidpier/internal/client"
	"droidpier/internal/profile"
)

// linkedHome points the user config directory at a short temporary home with
// a link to the given web console.
func linkedHome(t *testing.T, server string) paths {
	t.Helper()
	home, err := os.MkdirTemp("", "dp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	p, err := localPaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if server != "" {
		data, _ := json.Marshal(state{URL: server, Credential: "ID.SECRET", Laptop: "ID", User: "minji"})
		if err := os.WriteFile(p.state, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

type fakeConsole struct {
	mu       sync.Mutex
	devices  []Device
	requests []StateRequest
	status   int
}

func (f *fakeConsole) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ID.SECRET" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/api/devices":
			json.NewEncoder(w).Encode(Assignment{User: "minji", Devices: f.devices})
		case "/api/avds/state":
			var req StateRequest
			json.NewDecoder(r.Body).Decode(&req)
			f.requests = append(f.requests, req)
			if f.status != 0 {
				w.WriteHeader(f.status)
				json.NewEncoder(w).Encode(Error{Error: "할당받은 AVD만 시작하거나 중지할 수 있습니다."})
				return
			}
			for i := range f.devices {
				if f.devices[i].Name == req.Name {
					f.devices[i].State = map[string]string{"start": "starting", "stop": "stopping"}[req.Action]
				}
			}
			w.Write([]byte("{}"))
		default:
			http.NotFound(w, r)
		}
	})
}

func TestMergeCombinesServerAndAgentState(t *testing.T) {
	st := state{URL: "http://100.64.0.10:8080", User: "minji"}
	a := Assignment{Devices: []Device{
		{Name: "dev35", Kind: "avd", State: "running", API: 35, Image: "google_apis_playstore"},
		{Name: "pixel", Kind: "phone"},
		{Name: "lab", Kind: "avd", State: "stopped", Message: "SDK install failed"},
	}}
	snap := merge(st, a, true, []AgentDevice{
		{Name: "dev35", Connected: true, Serial: "emulator-5584"},
		{Name: "pixel", Message: "ADB device is unauthorized"},
	})
	data, _ := json.Marshal(snap)
	want := `{"version":1,"server":"http://100.64.0.10:8080","user":"minji","agent":{"running":true},"devices":[` +
		`{"name":"dev35","kind":"avd","state":"running","connected":true,"serial":"emulator-5584","api":35,"image":"google_apis_playstore","model":"","message":""},` +
		`{"name":"pixel","kind":"phone","state":"unknown","connected":false,"serial":"","api":0,"image":"","model":"","message":"ADB device is unauthorized"},` +
		`{"name":"lab","kind":"avd","state":"stopped","connected":false,"serial":"","api":0,"image":"","model":"","message":"SDK install failed"}]}`
	if string(data) != want {
		t.Fatalf("snapshot:\n%s\nwant:\n%s", data, want)
	}
	if data, _ := json.Marshal(merge(st, Assignment{}, false, nil)); !strings.Contains(string(data), `"devices":[]`) {
		t.Fatalf("devices must be an empty array, not null: %s", data)
	}
}

func TestClassifyUsesContractCodes(t *testing.T) {
	for want, err := range map[string]error{
		"not_linked":        errNotLinked,
		"unauthorized":      ErrRevoked,
		"agent_not_running": errAgentNotRunning,
		"offline":           &OfflineError{errors.New("dial tcp: connection refused")},
		"forbidden":         &HTTPError{Status: 403, Message: "no"},
		"not_found":         &CLIError{Code: "not_found", Message: "missing"},
		"conflict":          &HTTPError{Status: 409, Message: "busy"},
		"failed":            errors.New("boom"),
	} {
		if got := Classify(err).Code; got != want {
			t.Errorf("%v: got %s, want %s", err, got, want)
		}
	}
}

func TestDevicesAndAVDStateThroughWebAPI(t *testing.T) {
	console := &fakeConsole{devices: []Device{
		{Name: "dev35", Kind: "avd", State: "stopped", API: 35},
		{Name: "pixel", Kind: "phone", State: "unknown"},
	}}
	server := httptest.NewServer(console.handler(t))
	defer server.Close()
	linkedHome(t, server.URL)
	snap, err := Devices(context.Background())
	if err != nil || snap.User != "minji" || snap.Agent.Running || len(snap.Devices) != 2 {
		t.Fatalf("snapshot %+v %v", snap, err)
	}
	result, err := SetAVDState(context.Background(), "dev35", "start")
	if err != nil || !result.OK || result.Device == nil || result.Device.State != "starting" {
		t.Fatalf("start: %+v %v", result, err)
	}
	if _, err := SetAVDState(context.Background(), "pixel", "start"); Classify(err).Code != "invalid" {
		t.Fatalf("phones cannot be started: %v", err)
	}
	if _, err := SetAVDState(context.Background(), "ghost", "stop"); Classify(err).Code != "not_found" {
		t.Fatalf("unknown device: %v", err)
	}
	console.status = http.StatusForbidden
	if _, err := SetAVDState(context.Background(), "dev35", "stop"); Classify(err).Code != "forbidden" {
		t.Fatalf("forbidden: %v", err)
	}
	if _, err := ControlDevice(context.Background(), "connect", "dev35", ""); Classify(err).Code != "agent_not_running" {
		t.Fatalf("connect without agent: %v", err)
	}
	server.Close()
	if _, err := Devices(context.Background()); Classify(err).Code != "offline" {
		t.Fatalf("offline: %v", err)
	}
}

func TestDevicesWithoutLink(t *testing.T) {
	linkedHome(t, "")
	if _, err := Devices(context.Background()); Classify(err).Code != "not_linked" {
		t.Fatalf("got %v", err)
	}
}

func TestWatchDevicesStreamsChanges(t *testing.T) {
	console := &fakeConsole{devices: []Device{{Name: "dev35", Kind: "avd", State: "stopped"}}}
	server := httptest.NewServer(console.handler(t))
	defer server.Close()
	linkedHome(t, server.URL)
	r, w := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- WatchDevices(ctx, w); w.Close() }()
	lines := bufio.NewScanner(r)
	next := func() Snapshot {
		if !lines.Scan() {
			t.Fatal("stream ended")
		}
		var s Snapshot
		if err := json.Unmarshal(lines.Bytes(), &s); err != nil {
			t.Fatalf("%v: %s", err, lines.Bytes())
		}
		return s
	}
	if s := next(); s.Devices[0].State != "stopped" {
		t.Fatalf("first: %+v", s)
	}
	console.mu.Lock()
	console.devices[0].State = "running"
	console.mu.Unlock()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if s := next(); s.Devices[0].State == "running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("change was not streamed")
		}
	}
	cancel()
	go io.Copy(io.Discard, r)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestControlChannel(t *testing.T) {
	p := linkedHome(t, "")
	ln, err := listenControl(p)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(socketPath(p)); err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("socket permissions: %v %v", info.Mode(), err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go serveControl(ctx, ln, func(req controlRequest) controlResponse {
		return controlResponse{OK: req.Op == "status", Devices: []AgentDevice{{Name: req.Device}}}
	})
	if _, err := listenControl(p); err == nil {
		t.Fatal("a second agent must not take over the control socket")
	}
	resp, err := askAgent(ctx, p, controlRequest{Op: "status", Device: "dev35"})
	if err != nil || !resp.OK || resp.Devices[0].Name != "dev35" {
		t.Fatalf("round trip: %+v %v", resp, err)
	}
	cancel()
	time.Sleep(50 * time.Millisecond)
	if _, err := askAgent(context.Background(), p, controlRequest{Op: "status"}); !errors.Is(err, errAgentNotRunning) {
		t.Fatalf("closed agent: %v", err)
	}
}

func TestAgentControlPausesAndResumes(t *testing.T) {
	a := &agent{out: io.Discard, sessions: map[string]*session{}}
	a.log = a.writer("")
	attempts := 0
	s := &session{profile: profile.Profile{Name: "avd-dev35", Device: "dev35"}, wake: make(chan struct{}, 1), mode: client.ModeEmulator,
		connected: true, serial: "emulator-5584", attempt: func() { attempts++ }}
	a.sessions["avd-dev35"] = s
	if resp := a.control(controlRequest{Op: "disconnect", Device: "ghost"}); resp.Code != "not_found" {
		t.Fatalf("unknown device: %+v", resp)
	}
	if resp := a.control(controlRequest{Op: "disconnect", Device: "dev35"}); !resp.OK || !s.paused || attempts != 1 {
		t.Fatalf("disconnect: %+v paused=%v attempts=%d", resp, s.paused, attempts)
	}
	<-s.wake
	if resp := a.control(controlRequest{Op: "connect", Device: "avd-dev35", Mode: client.ModeDevice}); !resp.OK || s.paused || s.mode != client.ModeDevice || attempts != 2 {
		t.Fatalf("connect: %+v paused=%v mode=%s attempts=%d", resp, s.paused, s.mode, attempts)
	}
	if resp := a.control(controlRequest{Op: "connect", Device: "dev35", Mode: "usb"}); resp.Code != "invalid" {
		t.Fatalf("invalid mode: %+v", resp)
	}
	if got := a.control(controlRequest{Op: "status"}); len(got.Devices) != 1 || got.Devices[0].Name != "dev35" || got.Devices[0].Serial != "emulator-5584" {
		t.Fatalf("status: %+v", got)
	}
	if localPortOf("emulator-5584") != 5584 || localPortOf("127.0.0.1:41000") != 41000 {
		t.Fatal("local port parsing")
	}
}
