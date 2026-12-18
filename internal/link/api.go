// Package link connects a development PC to a DroidPier web console: it
// exchanges an install token for a revocable credential, writes web-managed
// profiles and keeps the assigned devices connected in the background.
package link

// JoinRequest exchanges a one-time install token for a laptop credential.
type JoinRequest struct {
	Token  string `json:"token"`
	Name   string `json:"name"`
	SSHKey string `json:"ssh_key"`
	ADBKey string `json:"adb_key"`
}

type JoinResponse struct {
	Credential string `json:"credential"`
	Laptop     string `json:"laptop"`
	Assignment
}

// Assignment is the current set of devices the laptop may forward to.
type Assignment struct {
	User    string   `json:"user"`
	SSH     SSH      `json:"ssh"`
	Devices []Device `json:"devices"`
}

// SSH is the restricted forwarding endpoint and its pinned host keys.
type SSH struct {
	User     string   `json:"user"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	HostKeys []string `json:"host_keys"`
}

type Device struct {
	Profile string `json:"profile"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	// State is running, stopped, starting, stopping, error or unknown.
	State   string `json:"state,omitempty"`
	API     int    `json:"api,omitempty"`
	Image   string `json:"image,omitempty"`
	Message string `json:"message,omitempty"`
	// ConsoleToken authenticates to the AVD's emulator console (port Port-1);
	// it is only sent to laptops of the assigned user.
	ConsoleToken string `json:"console_token,omitempty"`
}

// StateRequest starts or stops an assigned AVD.
type StateRequest struct {
	Name   string `json:"name"`
	Action string `json:"action"`
}

type Error struct {
	Error string `json:"error"`
}
