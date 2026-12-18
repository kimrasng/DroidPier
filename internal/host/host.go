package host

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// ErrUnavailable indicates that host management is not supported on this OS.
var ErrUnavailable = errors.New("host management requires a Linux host")

// AVD describes a registered emulator and its systemd service state. Status
// describes the service, not Android boot readiness.
type AVD struct {
	Name    string
	API     int
	Image   string
	ADBPort int
	Status  string
	// Key is the base64 ADB public key the guest trusts since its first boot.
	Key string
}

// DefaultImage is the Google Play x86-64 variant, a user build that enforces
// ADB key authentication (ro.adb.secure=1). The google_apis variant is a
// userdebug build whose ADB accepts any key (ro.adb.secure=0).
const DefaultImage = "google_apis_playstore"

// legacyImage is the variant of registrations created before images were selectable.
const legacyImage = "google_apis"

func ValidImage(image string) bool {
	return image == "google_apis" || image == "google_apis_playstore"
}

// EnforcesADBAuth reports whether the image's adbd rejects unregistered keys.
func EnforcesADBAuth(image string) bool { return image == "google_apis_playstore" }

func authNotice(image string) string {
	if EnforcesADBAuth(image) {
		return "ADB authentication: enforced; only the registered public key is accepted (user build)"
	}
	return "ADB authentication: NOT enforced; google_apis is a userdebug build (ro.adb.secure=0) that accepts any ADB key, so only the loopback port binding protects it. Use --image google_apis_playstore to enforce keys"
}

// PublicKeyToken returns the base64 key field of an adbkey.pub line, which the
// emulator passes to the guest as androidboot.qemu.adb.pubkey.
func PublicKeyToken(b []byte) (string, error) {
	normalized, err := NormalizePublicKey(b)
	if err != nil {
		return "", err
	}
	return strings.Fields(string(normalized))[0], nil
}

func imagePackage(api int, image string) string {
	return fmt.Sprintf("system-images;android-%d;%s;x86_64", api, image)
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
