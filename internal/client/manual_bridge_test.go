package client

import (
	"context"
	"net"
	"os"
	"os/signal"
	"strconv"
	"testing"
	"time"

	"droidpier/internal/profile"
)

// TestManualEmulatorBridge runs the emulator-mode connection against an
// emulator on non-scanned ports, standing in for the SSH tunnel to a remote AVD:
//
//	DROIDPIER_MANUAL_BRIDGE=127.0.0.1:5700 DROIDPIER_MANUAL_NAME=local35 \
//	  DROIDPIER_MANUAL_SECONDS=600 go test ./internal/client -run ManualEmulatorBridge -v
func TestManualEmulatorBridge(t *testing.T) {
	target := os.Getenv("DROIDPIER_MANUAL_BRIDGE")
	if target == "" {
		t.Skip("set DROIDPIER_MANUAL_BRIDGE=HOST:CONSOLE_PORT")
	}
	host, portText, _ := net.SplitHostPort(target)
	console, _ := strconv.Atoi(portText)
	seconds, _ := strconv.Atoi(os.Getenv("DROIDPIER_MANUAL_SECONDS"))
	remoteToken := os.Getenv("DROIDPIER_MANUAL_REMOTE_TOKEN")
	if remoteToken == "" {
		remoteToken, _ = localConsoleToken()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ctx, stop := context.WithTimeout(ctx, time.Duration(max(seconds, 5))*time.Second)
	defer stop()
	adb, err := openADB(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	p := profile.Profile{Name: "avd-" + os.Getenv("DROIDPIER_MANUAL_NAME"), Kind: profile.AVD, SSH: "manual", Port: console + 1,
		Device: os.Getenv("DROIDPIER_MANUAL_NAME"), ConsoleToken: remoteToken}
	never := make(chan struct{})
	err = runEmulator(ctx, adb, p, Options{Connected: func(serial string) { t.Logf("connected as %s", serial) }}, testWriter{t},
		dialTCP(net.JoinHostPort(host, strconv.Itoa(console+1))), dialTCP(net.JoinHostPort(host, strconv.Itoa(console))), never, nil)
	if err != nil {
		t.Fatal(err)
	}
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(string(p))
	return len(p), nil
}
