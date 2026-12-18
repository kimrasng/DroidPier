package link

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// The agent serves a local control channel on a Unix socket in the user's
// config directory (AF_UNIX is also available on Windows 10 and later).
// Each connection carries one JSON request line and one JSON response line.

type controlRequest struct {
	Op     string `json:"op"` // status, connect or disconnect
	Device string `json:"device,omitempty"`
	Mode   string `json:"mode,omitempty"`
}

// AgentDevice is the agent's view of one assigned device.
type AgentDevice struct {
	Name      string `json:"name"`
	Profile   string `json:"profile"`
	Connected bool   `json:"connected"`
	Paused    bool   `json:"paused"`
	Serial    string `json:"serial"`
	Mode      string `json:"mode"`
	Message   string `json:"message"`
}

type controlResponse struct {
	OK      bool          `json:"ok"`
	Error   string        `json:"error,omitempty"`
	Code    string        `json:"code,omitempty"`
	Devices []AgentDevice `json:"devices,omitempty"`
}

var errAgentNotRunning = errors.New("the background agent is not running")

// socketPath is in the config directory unless that path exceeds the Unix
// socket limit (104 bytes on macOS), then in a per-user name under /tmp.
func socketPath(p paths) string {
	path := filepath.Join(p.dir, "agent.sock")
	if len(path) < 100 || runtime.GOOS == "windows" {
		return path
	}
	return filepath.Join(os.TempDir(), "remote-android-"+strconv.Itoa(os.Getuid())+".sock")
}

// listenControl claims the control socket, refusing if another agent answers.
func listenControl(p paths) (net.Listener, error) {
	path := socketPath(p)
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		conn.Close()
		return nil, errors.New("another remote-android agent is already running")
	}
	_ = os.Remove(path)
	old := umask(0o077)
	ln, err := net.Listen("unix", path)
	umask(old)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return ln, nil
}

func serveControl(ctx context.Context, ln net.Listener, handle func(controlRequest) controlResponse) {
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
			line, err := bufio.NewReaderSize(conn, 4096).ReadBytes('\n')
			var req controlRequest
			if err != nil || json.Unmarshal(line, &req) != nil {
				_ = json.NewEncoder(conn).Encode(controlResponse{Error: "invalid request", Code: "invalid"})
				return
			}
			_ = json.NewEncoder(conn).Encode(handle(req))
		}()
	}
}

func askAgent(ctx context.Context, p paths, req controlRequest) (controlResponse, error) {
	var d net.Dialer
	dial, cancel := context.WithTimeout(ctx, 2*time.Second)
	conn, err := d.DialContext(dial, "unix", socketPath(p))
	cancel()
	if err != nil {
		return controlResponse{}, errAgentNotRunning
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return controlResponse{}, err
	}
	var resp controlResponse
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return controlResponse{}, err
	}
	return resp, nil
}
