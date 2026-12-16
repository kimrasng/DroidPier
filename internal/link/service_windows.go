package link

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
)

func schtasks(ctx context.Context, args ...string) error {
	output, err := exec.CommandContext(ctx, "schtasks.exe", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("schtasks %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(output)), err)
	}
	return nil
}

func installService(ctx context.Context, exe string) (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	p, err := localPaths()
	if err != nil {
		return "", err
	}
	log := filepath.Join(p.dir, "agent.log")
	definition := filepath.Join(p.dir, "agent-task.xml")
	if err := writeFile(definition, utf16File(taskXML(exe, u.Username, log))); err != nil {
		return "", err
	}
	defer os.Remove(definition)
	_ = schtasks(ctx, "/End", "/TN", agentTask)
	if err := schtasks(ctx, "/Create", "/TN", agentTask, "/XML", definition, "/F"); err != nil {
		return "", err
	}
	if err := schtasks(ctx, "/Run", "/TN", agentTask); err != nil {
		return "", err
	}
	return fmt.Sprintf("Scheduled Task %s at logon (log: %s)", agentTask, log), nil
}

func uninstallService(ctx context.Context) error {
	if exec.CommandContext(ctx, "schtasks.exe", "/Query", "/TN", agentTask).Run() != nil {
		return nil
	}
	_ = schtasks(ctx, "/End", "/TN", agentTask)
	return schtasks(ctx, "/Delete", "/TN", agentTask, "/F")
}
