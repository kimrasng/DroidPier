//go:build linux

package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// List returns registered AVDs, including incomplete registrations. Service
// state is not an indication that the guest has finished booting.
func (Manager) List(ctx context.Context) ([]AVD, error) {
	a, err := newApp(ctx, strings.NewReader(""), io.Discard, io.Discard)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(a.root)
	if os.IsNotExist(err) {
		return []AVD{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read AVD registrations: %w", err)
	}
	result := make([]AVD, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() || !validName.MatchString(entry.Name()) {
			continue
		}
		c, err := a.load(entry.Name())
		if err != nil {
			result = append(result, AVD{Name: entry.Name(), Status: "incomplete"})
			continue
		}
		unit, err := os.Stat(filepath.Join(a.units, unitName(c.Name)))
		if err != nil || !unit.Mode().IsRegular() {
			result = append(result, AVD{Name: c.Name, API: c.API, Status: "incomplete"})
			continue
		}
		key, _ := os.ReadFile(filepath.Join(a.root, c.Name, ".android", "adbkey.pub"))
		token, _ := PublicKeyToken(key)
		result = append(result, AVD{Name: c.Name, API: c.API, Image: c.Image, ADBPort: c.ConsolePort + 1, Status: serviceState(ctx, c.Name), Key: token})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func serviceState(ctx context.Context, name string) string {
	b, _ := exec.CommandContext(ctx, "systemctl", "--user", "is-active", unitName(name)).Output()
	state := strings.TrimSpace(string(b))
	switch state {
	case "active", "inactive", "failed", "activating", "deactivating", "reloading", "maintenance", "refreshing":
		return state
	default:
		return "unknown"
	}
}

// Create installs and registers an AVD without accepting SDK licenses.
func (Manager) Create(ctx context.Context, name string, api int, image string, key []byte) (AVD, error) {
	if !validName.MatchString(name) {
		return AVD{}, errors.New("AVD name must be 1-48 ASCII letters, digits, underscores or hyphens, beginning with a letter or digit")
	}
	if api < 21 || api > 100 {
		return AVD{}, errors.New("invalid API level")
	}
	if !ValidImage(image) {
		return AVD{}, fmt.Errorf("unsupported image %q", image)
	}
	pub, err := NormalizePublicKey(key)
	if err != nil {
		return AVD{}, err
	}
	a, err := newApp(ctx, strings.NewReader(""), io.Discard, io.Discard)
	if err != nil {
		return AVD{}, err
	}
	a.nonInteractive = true
	if err = a.createWithKey(name, api, image, pub); err != nil {
		return AVD{}, err
	}
	c, err := a.load(name)
	if err != nil {
		return AVD{}, fmt.Errorf("created AVD but could not read registration: %w", err)
	}
	token, _ := PublicKeyToken(pub)
	return AVD{Name: c.Name, API: c.API, Image: c.Image, ADBPort: c.ConsolePort + 1, Status: serviceState(ctx, name), Key: token}, nil
}

// Rekey wipes the AVD's userdata and snapshots so that the guest adopts a new
// ADB public key on its next first boot.
func (Manager) Rekey(ctx context.Context, name string, key []byte) error {
	if !validName.MatchString(name) {
		return errors.New("invalid AVD name")
	}
	pub, err := NormalizePublicKey(key)
	if err != nil {
		return err
	}
	a, err := newApp(ctx, strings.NewReader(""), io.Discard, io.Discard)
	if err != nil {
		return err
	}
	if err := a.rekeyWithKey(name, pub); err != nil {
		return fmt.Errorf("rekey AVD; check the systemd user manager and service logs: %w", err)
	}
	return nil
}

func (Manager) SetRunning(ctx context.Context, name string, running bool) error {
	if !validName.MatchString(name) {
		return errors.New("invalid AVD name")
	}
	a, err := newApp(ctx, strings.NewReader(""), io.Discard, io.Discard)
	if err != nil {
		return err
	}
	if running {
		if err := a.start(name, false); err != nil {
			return fmt.Errorf("start AVD; check the systemd user manager and service logs: %w", err)
		}
		return nil
	}
	if err := a.stop(name); err != nil {
		return fmt.Errorf("stop AVD; check the systemd user manager and service logs: %w", err)
	}
	return nil
}

// ConsoleToken returns the emulator console token of an AVD. The emulator
// writes it under the AVD's isolated HOME on first start.
func (Manager) ConsoleToken(ctx context.Context, name string) (string, error) {
	if !validName.MatchString(name) {
		return "", errors.New("invalid AVD name")
	}
	a, err := newApp(ctx, strings.NewReader(""), io.Discard, io.Discard)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(a.root, name, ".emulator_console_auth_token"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(data))
	if len(token) > 256 || strings.ContainsAny(token, " \t\r\n\x00") {
		return "", errors.New("invalid emulator console token")
	}
	return token, nil
}
