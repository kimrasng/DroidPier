package link

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func unitPath() (string, error) {
	conf := os.Getenv("XDG_CONFIG_HOME")
	if conf == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		conf = filepath.Join(home, ".config")
	}
	return filepath.Join(conf, "systemd", "user", agentUnit), nil
}

func systemctl(ctx context.Context, args ...string) error {
	output, err := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(output)), err)
	}
	return nil
}

func installService(ctx context.Context, exe string) (string, error) {
	// WSL and minimal containers often have no systemd user manager.
	if _, err := exec.LookPath("systemctl"); err != nil {
		return "", fmt.Errorf("%w: systemctl not found", errServiceUnsupported)
	}
	if err := systemctl(ctx, "show-environment"); err != nil {
		return "", fmt.Errorf("%w: no systemd user session (%v)", errServiceUnsupported, err)
	}
	if strings.ContainsAny(exe, "\r\n\x00") {
		return "", errors.New("executable path contains control characters")
	}
	path, err := unitPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	if err := writeFile(path, []byte(systemdUnit(exe))); err != nil {
		return "", err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", agentUnit}, {"restart", agentUnit}} {
		if err := systemctl(ctx, args...); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("systemd user service %s (log: journalctl --user -u %s)", path, agentUnit), nil
}

func uninstallService(ctx context.Context) error {
	path, err := unitPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	_ = systemctl(ctx, "disable", "--now", agentUnit)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = systemctl(ctx, "daemon-reload")
	return nil
}
