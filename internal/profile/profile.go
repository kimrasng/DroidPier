package profile

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
)

type Kind string

const (
	AVD   Kind = "avd"
	Phone Kind = "phone"
)

var (
	profileName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	sshTarget   = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_.-]*@)?[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
)

// Profile describes one remote device. SSHPort, Identity and KnownHosts are
// set for profiles linked to a web console, which do not use ~/.ssh/config.
type Profile struct {
	Name       string `json:"-"`
	SSH        string `json:"ssh"`
	Kind       Kind   `json:"kind"`
	Phone      string `json:"phone,omitempty"`
	Port       int    `json:"port"`
	SSHPort    int    `json:"ssh_port,omitempty"`
	Identity   string `json:"identity,omitempty"`
	KnownHosts string `json:"known_hosts,omitempty"`
	Managed    bool   `json:"managed,omitempty"`
	// Device is the device's name on the server, such as the AVD name.
	Device string `json:"device,omitempty"`
	// ConsoleToken authenticates to the remote AVD's emulator console.
	ConsoleToken string `json:"console_token,omitempty"`
}

func ValidateName(name string) error {
	if !profileName.MatchString(name) {
		return fmt.Errorf("invalid profile name %q: use 1–32 lowercase letters, digits or hyphens, starting with a letter or digit", name)
	}
	return nil
}

// DeviceName derives the profile name used for a device assigned in the web console.
func DeviceName(kind Kind, device string) string {
	name := string(kind) + "-" + strings.ToLower(device)
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, name)
	if len(name) > 32 {
		name = strings.TrimRight(name[:32], "-")
	}
	return name
}

func (p Profile) Validate() error {
	if err := ValidateName(p.Name); err != nil {
		return err
	}
	if !sshTarget.MatchString(p.SSH) {
		return fmt.Errorf("invalid SSH target %q: use an SSH host alias or [user@]hostname", p.SSH)
	}
	if p.Port < 1 || p.Port > 65535 {
		return fmt.Errorf("invalid device port %d: use a port from 1 through 65535", p.Port)
	}
	if p.SSHPort < 0 || p.SSHPort > 65535 {
		return fmt.Errorf("invalid SSH port %d", p.SSHPort)
	}
	for _, path := range []string{p.Identity, p.KnownHosts} {
		if path != "" && (!filepath.IsAbs(path) || strings.ContainsAny(path, "\"\r\n\x00")) {
			return fmt.Errorf("invalid SSH file path %q: use an absolute path without quotes", path)
		}
	}
	if strings.ContainsAny(p.ConsoleToken, " \t\r\n\x00") || len(p.ConsoleToken) > 256 {
		return fmt.Errorf("invalid emulator console token")
	}
	if (p.Identity == "") != (p.KnownHosts == "") {
		return fmt.Errorf("a dedicated SSH identity requires its own known_hosts file")
	}
	switch p.Kind {
	case AVD:
		if p.Phone != "" {
			return fmt.Errorf("an AVD profile cannot contain a phone IP")
		}
	case Phone:
		ip, err := netip.ParseAddr(p.Phone)
		if err != nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Zone() != "" {
			return fmt.Errorf("invalid phone IP %q: use the IP shown in Wireless debugging", p.Phone)
		}
	default:
		return fmt.Errorf("unknown profile kind %q", p.Kind)
	}
	return nil
}

// DeviceName is the server-side device name shown to local tools.
func (p Profile) DeviceName() string {
	if p.Device != "" {
		return p.Device
	}
	return strings.TrimPrefix(strings.TrimPrefix(p.Name, "avd-"), "phone-")
}

func (p Profile) DeviceHost() string {
	if p.Kind == Phone {
		// The parser accepts bare IPs. JoinHostPort adds IPv6 brackets as needed.
		return p.Phone
	}
	return "127.0.0.1"
}
