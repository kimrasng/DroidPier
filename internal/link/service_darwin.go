package link

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func launchPaths() (plist, logs string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchLabel+".plist"), filepath.Join(home, "Library", "Logs", "DroidPier"), nil
}

func installService(ctx context.Context, exe string) (string, error) {
	plist, logs, err := launchPaths()
	if err != nil {
		return "", err
	}
	for _, dir := range []string{filepath.Dir(plist), logs} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
	}
	log := filepath.Join(logs, "agent.log")
	if err := writeFile(plist, []byte(launchdPlist(exe, log))); err != nil {
		return "", err
	}
	domain := "gui/" + strconv.Itoa(os.Getuid())
	_ = exec.CommandContext(ctx, "launchctl", "bootout", domain+"/"+launchLabel).Run()
	if output, err := exec.CommandContext(ctx, "launchctl", "bootstrap", domain, plist).CombinedOutput(); err != nil {
		return "", fmt.Errorf("launchctl bootstrap: %s: %w", strings.TrimSpace(string(output)), err)
	}
	return fmt.Sprintf("LaunchAgent %s (log: %s)", plist, log), nil
}

func uninstallService(ctx context.Context) error {
	plist, _, err := launchPaths()
	if err != nil {
		return err
	}
	if _, err := os.Stat(plist); os.IsNotExist(err) {
		return nil
	}
	_ = exec.CommandContext(ctx, "launchctl", "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+launchLabel).Run()
	if err := os.Remove(plist); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
