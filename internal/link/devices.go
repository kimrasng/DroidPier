package link

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// CLIError carries a stable machine-readable code for --json output.
type CLIError struct {
	Code    string `json:"code"`
	Message string `json:"error"`
}

func (e *CLIError) Error() string { return e.Message }

// Classify converts an error into a CLIError with a contract code.
func Classify(err error) *CLIError {
	var cli *CLIError
	var httpErr *HTTPError
	var offline *OfflineError
	switch {
	case errors.As(err, &cli):
		return cli
	case errors.Is(err, errNotLinked):
		return &CLIError{"not_linked", err.Error()}
	case errors.Is(err, ErrRevoked):
		return &CLIError{"unauthorized", err.Error()}
	case errors.Is(err, errAgentNotRunning):
		return &CLIError{"agent_not_running", err.Error() + "; run `remote-android agent` or reinstall the background agent"}
	case errors.As(err, &offline):
		return &CLIError{"offline", err.Error()}
	case errors.As(err, &httpErr) && httpErr.Status == http.StatusForbidden:
		return &CLIError{"forbidden", httpErr.Message}
	case errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound:
		return &CLIError{"not_found", httpErr.Message}
	case errors.As(err, &httpErr) && httpErr.Status == http.StatusConflict:
		return &CLIError{"conflict", httpErr.Message}
	case errors.As(err, &httpErr) && httpErr.Status >= 500:
		return &CLIError{"server_error", httpErr.Message}
	default:
		return &CLIError{"failed", err.Error()}
	}
}

// Snapshot is the `devices --json` document for IDE integrations.
type Snapshot struct {
	Version int              `json:"version"`
	Server  string           `json:"server"`
	User    string           `json:"user"`
	Agent   AgentInfo        `json:"agent"`
	Devices []DeviceSnapshot `json:"devices"`
}

type AgentInfo struct {
	Running bool `json:"running"`
}

type DeviceSnapshot struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	State     string `json:"state"`
	Connected bool   `json:"connected"`
	Serial    string `json:"serial"`
	API       int    `json:"api"`
	Image     string `json:"image"`
	Model     string `json:"model"`
	Message   string `json:"message"`
}

func merge(st state, assignment Assignment, agentRunning bool, agentDevices []AgentDevice) Snapshot {
	snap := Snapshot{Version: 1, Server: st.URL, User: st.User, Agent: AgentInfo{Running: agentRunning}, Devices: []DeviceSnapshot{}}
	byName := make(map[string]AgentDevice, len(agentDevices))
	for _, d := range agentDevices {
		byName[d.Name] = d
	}
	for _, d := range assignment.Devices {
		state := d.State
		if state == "" {
			state = "unknown"
		}
		row := DeviceSnapshot{Name: d.Name, Kind: d.Kind, State: state, API: d.API, Image: d.Image, Message: d.Message}
		if a, ok := byName[d.Name]; ok {
			row.Connected, row.Serial = a.Connected, a.Serial
			switch {
			case a.Paused:
				row.Message = "disconnected on this laptop"
			case !a.Connected && a.Message != "":
				row.Message = a.Message
			}
		}
		snap.Devices = append(snap.Devices, row)
	}
	return snap
}

type devicesClient struct {
	paths paths
	state state
}

func openDevicesClient() (devicesClient, error) {
	p, err := localPaths()
	if err != nil {
		return devicesClient{}, err
	}
	st, err := loadState(p)
	if err != nil {
		return devicesClient{}, err
	}
	return devicesClient{paths: p, state: st}, nil
}

func (c devicesClient) assignment(ctx context.Context) (Assignment, error) {
	var a Assignment
	err := call(ctx, http.MethodGet, c.state.URL, "/api/devices", c.state.Credential, nil, &a)
	return a, err
}

func (c devicesClient) agent(ctx context.Context) (bool, []AgentDevice) {
	resp, err := askAgent(ctx, c.paths, controlRequest{Op: "status"})
	if err != nil || !resp.OK {
		return false, nil
	}
	return true, resp.Devices
}

// Devices returns the current snapshot from the web console and the local agent.
func Devices(ctx context.Context) (Snapshot, error) {
	c, err := openDevicesClient()
	if err != nil {
		return Snapshot{}, err
	}
	a, err := c.assignment(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	running, devices := c.agent(ctx)
	return merge(c.state, a, running, devices), nil
}

// WatchDevices writes an NDJSON snapshot whenever something changes and at
// least every 30 seconds, until ctx ends. Failures are written as error lines
// and retried, so a consumer can keep the stream open across outages.
func WatchDevices(ctx context.Context, out io.Writer) error {
	c, err := openDevicesClient()
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	var last []byte
	var lastWrite time.Time
	var cached Assignment
	var fetched time.Time
	var fetchErr error
	for {
		if fetched.IsZero() || time.Since(fetched) >= 10*time.Second {
			a, err := c.assignment(ctx)
			fetched, fetchErr = time.Now(), err
			if err == nil {
				cached = a
			}
			if errors.Is(err, ErrRevoked) {
				return err
			}
		}
		var line any
		if fetchErr != nil {
			line = Classify(fetchErr)
		} else {
			running, devices := c.agent(ctx)
			line = merge(c.state, cached, running, devices)
		}
		data, err := json.Marshal(line)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, last) || time.Since(lastWrite) >= 30*time.Second {
			if err := enc.Encode(json.RawMessage(data)); err != nil {
				return err
			}
			last, lastWrite = data, time.Now()
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
}

// DeviceResult is the --json output of `device` subcommands.
type DeviceResult struct {
	OK     bool            `json:"ok"`
	Device *DeviceSnapshot `json:"device,omitempty"`
}

func find(snap Snapshot, name string) (*DeviceSnapshot, error) {
	for i := range snap.Devices {
		if snap.Devices[i].Name == name {
			return &snap.Devices[i], nil
		}
	}
	return nil, &CLIError{"not_found", fmt.Sprintf("device %q is not assigned to you", name)}
}

// SetAVDState starts or stops an assigned AVD through the web console.
func SetAVDState(ctx context.Context, name, action string) (DeviceResult, error) {
	c, err := openDevicesClient()
	if err != nil {
		return DeviceResult{}, err
	}
	a, err := c.assignment(ctx)
	if err != nil {
		return DeviceResult{}, err
	}
	running, devices := c.agent(ctx)
	device, err := find(merge(c.state, a, running, devices), name)
	if err != nil {
		return DeviceResult{}, err
	}
	if device.Kind != "avd" {
		return DeviceResult{}, &CLIError{"invalid", "only AVDs can be started or stopped"}
	}
	if err := call(ctx, http.MethodPost, c.state.URL, "/api/avds/state", c.state.Credential, StateRequest{Name: name, Action: action}, nil); err != nil {
		return DeviceResult{}, err
	}
	if snap, err := Devices(ctx); err == nil {
		device, _ = find(snap, name)
	}
	return DeviceResult{OK: true, Device: device}, nil
}

// ControlDevice asks the running agent to connect or disconnect a device.
func ControlDevice(ctx context.Context, op, name, mode string) (DeviceResult, error) {
	p, err := localPaths()
	if err != nil {
		return DeviceResult{}, err
	}
	if _, err := loadState(p); err != nil {
		return DeviceResult{}, err
	}
	resp, err := askAgent(ctx, p, controlRequest{Op: op, Device: name, Mode: mode})
	if err != nil {
		return DeviceResult{}, err
	}
	if !resp.OK {
		return DeviceResult{}, &CLIError{resp.Code, resp.Error}
	}
	result := DeviceResult{OK: true}
	if len(resp.Devices) == 1 {
		d := resp.Devices[0]
		result.Device = &DeviceSnapshot{Name: d.Name, Connected: d.Connected, Serial: d.Serial, Message: d.Message, State: "unknown"}
		if snap, err := Devices(ctx); err == nil {
			if full, err := find(snap, d.Name); err == nil {
				result.Device = full
			}
		}
	}
	return result, nil
}
