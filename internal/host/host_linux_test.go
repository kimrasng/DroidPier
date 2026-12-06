//go:build linux

package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fakeExecutable(t *testing.T, path, script string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (string, string) {
	t.Helper()
	tmp := t.TempDir()
	sdk := filepath.Join(tmp, "sdk with spaces")
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	bin := filepath.Join(tmp, "bin")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	log := filepath.Join(tmp, "commands")
	t.Setenv("FAKE_LOG", log)
	fakeExecutable(t, filepath.Join(sdk, "cmdline-tools/latest/bin/sdkmanager"), `printf '%s\n' "sdkmanager $*" >> "$FAKE_LOG"`)
	fakeExecutable(t, filepath.Join(sdk, "cmdline-tools/latest/bin/avdmanager"), `printf '%s\n' "avdmanager $* HOME=$HOME ANDROID_AVD_HOME=$ANDROID_AVD_HOME" >> "$FAKE_LOG"`)
	fakeExecutable(t, filepath.Join(sdk, "emulator/emulator"), `printf '%s\n' "emulator $* HOME=$HOME" >> "$FAKE_LOG"`)
	fakeExecutable(t, filepath.Join(bin, "systemctl"), `printf '%s\n' "systemctl $*" >> "$FAKE_LOG"
case "$*" in *is-active*) echo active;; esac`)
	key := filepath.Join(tmp, "adbkey.pub")
	if err := os.WriteFile(key, []byte(base64.StdEncoding.EncodeToString(make([]byte, 524))+" user@pc\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return key, log
}

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errs bytes.Buffer
	err := Run(context.Background(), args, strings.NewReader("no\n"), &out, &errs)
	return out.String() + errs.String(), err
}

func TestCreateLifecycleAndIsolation(t *testing.T) {
	key, log := setup(t)
	out, err := run(t, "avd", "create", "dev35", "--api", "35", "--adb-public-key", key)
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "ADB port:") || !strings.Contains(out, "pending") && !strings.Contains(out, "runtime validation") {
		t.Fatal(out)
	}
	dir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "droidpier", "avds", "dev35")
	if _, err = os.Stat(filepath.Join(dir, ".android", "adbkey.pub")); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, ".android", "adbkey")); !os.IsNotExist(err) {
		t.Fatalf("unexpected private key: %v", err)
	}
	if _, err = run(t, "avd", "create", "dev35", "--adb-public-key", key); err == nil {
		t.Fatal("duplicate accepted")
	}
	out, err = run(t, "avd", "start", "dev35")
	if err != nil || !strings.Contains(out, "Boot: unknown") {
		t.Fatal(out, err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DROIDPIER_TEST_AVD_EXEC", "1")
	if output, err := exec.Command(exe, "-test.run=^TestEmulatorServiceEntrypoint$").CombinedOutput(); err != nil {
		t.Fatalf("emulator entrypoint: %v: %s", err, output)
	}
	if _, err = run(t, "avd", "stop", "dev35"); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatal("data removed", err)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "HOME="+dir) || strings.Contains(s, "-skip-adb-auth") || strings.Contains(s, "-wipe-data") || !strings.Contains(s, "systemctl --user stop droidpier-dev35.service") {
		t.Fatal(s)
	}
}

func TestEmulatorServiceEntrypoint(t *testing.T) {
	if os.Getenv("DROIDPIER_TEST_AVD_EXEC") != "1" {
		return
	}
	if out, err := run(t, "avd", "_exec", "dev35"); err != nil {
		t.Fatal(out, err)
	}
	t.Fatal("the entrypoint returned instead of executing the emulator")
}

func TestValidationAndFailureCleanup(t *testing.T) {
	key, _ := setup(t)
	if _, err := run(t, "avd", "create", "../bad", "--adb-public-key", key); err == nil {
		t.Fatal("invalid name accepted")
	}
	if err := os.WriteFile(key, []byte("-----BEGIN PRIVATE KEY-----"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "avd", "create", "dev", "--adb-public-key", key); err == nil {
		t.Fatal("invalid key accepted")
	}
	if err := os.WriteFile(key, []byte(base64.StdEncoding.EncodeToString(make([]byte, 524))), 0600); err != nil {
		t.Fatal(err)
	}
	sdk := os.Getenv("ANDROID_HOME")
	fakeExecutable(t, filepath.Join(sdk, "cmdline-tools/latest/bin/avdmanager"), "exit 1")
	if _, err := run(t, "avd", "create", "dev", "--adb-public-key", key); err == nil {
		t.Fatal("expected avdmanager failure")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_DATA_HOME"), "droidpier", "avds", "dev")); !os.IsNotExist(err) {
		t.Fatalf("incomplete creation not cleaned: %v", err)
	}
}

func TestCollisionDoesNotOverwrite(t *testing.T) {
	key, _ := setup(t)
	unit := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "systemd", "user", "droidpier-dev.service")
	if err := os.MkdirAll(filepath.Dir(unit), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "avd", "create", "dev", "--adb-public-key", key); err == nil {
		t.Fatal("collision accepted")
	}
	b, _ := os.ReadFile(unit)
	if string(b) != "existing" {
		t.Fatal("unit overwritten")
	}
}

func TestStartRejectsOccupiedPort(t *testing.T) {
	key, _ := setup(t)
	if out, err := run(t, "avd", "create", "dev", "--adb-public-key", key); err != nil {
		t.Fatal(out, err)
	}
	a := app{root: filepath.Join(os.Getenv("XDG_DATA_HOME"), "droidpier", "avds")}
	c, err := a.load("dev")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", c.ConsolePort))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	fakeExecutable(t, filepath.Join(strings.Split(os.Getenv("PATH"), ":")[0], "systemctl"), `case "$*" in *is-active*) exit 3;; esac`)
	if _, err := run(t, "avd", "start", "dev"); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("expected occupied-port error, got %v", err)
	}
}
