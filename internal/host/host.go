package host

import (
	"encoding/base64"
	"errors"
	"strings"
)

// ErrUnavailable indicates that host management is not supported on this OS.
var ErrUnavailable = errors.New("host management requires a Linux host")

// AVD describes a registered emulator and its systemd service state. Status
// describes the service, not Android boot readiness.
type AVD struct {
	Name    string
	API     int
	ADBPort int
	Status  string
}

type Manager struct{}

// NormalizePublicKey validates and canonicalizes one Android ADB public key.
func NormalizePublicKey(b []byte) ([]byte, error) {
	line := strings.TrimSuffix(string(b), "\n")
	line = strings.TrimSuffix(line, "\r")
	if len(b) > 8192 || strings.ContainsAny(line, "\r\n") {
		return nil, errors.New("expected exactly one ADB public key")
	}
	fields := strings.Fields(string(b))
	if len(fields) < 1 || len(fields) > 2 {
		return nil, errors.New("expected one ADB public key and optional comment")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(fields[0])
	if err != nil || len(raw) != 524 {
		return nil, errors.New("invalid ADB public key (expected Android RSA public key, not a private key)")
	}
	normalized := base64.StdEncoding.EncodeToString(raw)
	if len(fields) == 2 {
		if second, err := base64.StdEncoding.Strict().DecodeString(fields[1]); err == nil && len(second) == 524 {
			return nil, errors.New("expected exactly one ADB public key")
		}
		normalized += " " + fields[1]
	}
	return []byte(normalized + "\n"), nil
}
