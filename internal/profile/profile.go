package profile

import (
	"fmt"
	"net/netip"
	"regexp"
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

type Profile struct {
	Name  string `json:"-"`
	SSH   string `json:"ssh"`
	Kind  Kind   `json:"kind"`
	Phone string `json:"phone,omitempty"`
	Port  int    `json:"port"`
}

func ValidateName(name string) error {
	if !profileName.MatchString(name) {
		return fmt.Errorf("invalid profile name %q: use 1–32 lowercase letters, digits or hyphens, starting with a letter or digit", name)
	}
	return nil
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

func (p Profile) DeviceHost() string {
	if p.Kind == Phone {
		// The parser accepts bare IPs. JoinHostPort adds IPv6 brackets as needed.
		return p.Phone
	}
	return "127.0.0.1"
}
