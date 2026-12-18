package client

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"droidpier/internal/profile"
)

type Options struct {
	ADBPath     string
	PairPort    int
	PairingCode func(context.Context) ([]byte, error)
	// LocalPort is a preferred loopback port (the console port in emulator
	// mode); another is chosen if it is busy.
	LocalPort int
	// Mode is "emulator" (default for AVDs: emulator-55xx serials) or
	// "device" (an adb connect 127.0.0.1:port serial).
	Mode      string
	Connected func(serial string)
}

const (
	ModeEmulator = "emulator"
	ModeDevice   = "device"
)

func prepare(ctx context.Context, p profile.Profile, options Options) (adbClient, sshClient, error) {
	if err := p.Validate(); err != nil {
		return adbClient{}, sshClient{}, err
	}
	if options.PairPort != 0 &&
		(p.Kind != profile.Phone || options.PairPort < 1 || options.PairPort > 65535 ||
			options.PairPort == p.Port || options.PairingCode == nil) {
		return adbClient{}, sshClient{}, fmt.Errorf("--pair-port requires a phone and a pairing port distinct from its connection port")
	}
	setup, cancelSetup := context.WithTimeout(ctx, 15*time.Second)
	defer cancelSetup()
	adb, err := openADB(setup, options.ADBPath)
	if err != nil {
		return adbClient{}, sshClient{}, err
	}
	if _, err = adb.checkServer(setup); err != nil {
		return adbClient{}, sshClient{}, err
	}
	ssh, err := openSSH(setup, p)
	return adb, ssh, err
}

// Pair pairs a phone through a temporary tunnel without opening a connection.
func Pair(ctx context.Context, p profile.Profile, options Options, out io.Writer) error {
	if options.PairPort == 0 {
		return fmt.Errorf("--pair-port is required")
	}
	adb, ssh, err := prepare(ctx, p, options)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "ADB: %s\n", adb.path)
	return pairPhone(ctx, adb, ssh, p.Phone, options, out)
}

func Connect(ctx context.Context, p profile.Profile, options Options, out, stderr io.Writer) error {
	if options.Mode != "" && options.Mode != ModeEmulator && options.Mode != ModeDevice {
		return fmt.Errorf("--as must be emulator or device")
	}
	adb, ssh, err := prepare(ctx, p, options)
	if err != nil {
		return err
	}
	if p.Kind == profile.AVD && options.Mode != ModeDevice {
		return connectEmulator(ctx, adb, ssh, p, options, out)
	}

	fmt.Fprintf(out, "ADB: %s\n", adb.path)
	if options.PairPort != 0 {
		if err := pairPhone(ctx, adb, ssh, p.Phone, options, out); err != nil {
			return err
		}
	}

	startup, cancelStartup := context.WithTimeout(ctx, 20*time.Second)
	t, err := ssh.openTunnel(startup, p.DeviceHost(), p.Port, options.LocalPort)
	cancelStartup()
	if err != nil {
		return err
	}
	defer t.close()

	connectCtx, cancelConnect := context.WithTimeout(ctx, 15*time.Second)
	defer cancelConnect()
	occupied, err := adb.serialExists(connectCtx, t.serial)
	if err != nil {
		return err
	}
	if occupied {
		return fmt.Errorf("local ADB already knows %s; reconnect to pick another loopback port", t.serial)
	}

	ownsSerial := true
	defer func() {
		if !ownsSerial {
			return
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := adb.disconnect(cleanup, t.serial); err != nil {
			fmt.Fprintf(stderr, "Warning: %v\n", err)
		}
	}()
	output, err := adb.run(connectCtx, nil, "connect", t.serial)
	if strings.Contains(output, "already connected to "+t.serial) {
		ownsSerial = false
		return fmt.Errorf("another ADB session already claimed %s; reconnect to pick another loopback port", t.serial)
	}
	if err != nil {
		select {
		case <-t.done:
			return t.exitError(p.SSH)
		default:
			return adbConnectError(p, t, output, err)
		}
	}
	if err := waitForDevice(connectCtx, adb, p, t, output); err != nil {
		return err
	}
	cancelConnect()
	if options.Connected != nil {
		options.Connected(t.serial)
	}
	fmt.Fprintf(out, "Connected %s as %s. Select the device in Android Studio. Press Ctrl+C to disconnect.\n", p.Name, t.serial)
	if err := monitor(ctx, adb, p, t); err != nil {
		return err
	}
	fmt.Fprintf(out, "Disconnecting %s (%s).\n", p.Name, t.serial)
	return nil
}

func pairPhone(ctx context.Context, adb adbClient, ssh sshClient, phone string, options Options, out io.Writer) error {
	startup, cancelStartup := context.WithTimeout(ctx, 20*time.Second)
	t, err := ssh.openTunnel(startup, phone, options.PairPort, 0)
	cancelStartup()
	if err != nil {
		return err
	}
	defer t.close()
	prompt, cancelPrompt := context.WithTimeout(ctx, 2*time.Minute)
	defer cancelPrompt()
	go func() {
		select {
		case <-t.done:
			cancelPrompt()
		case <-prompt.Done():
		}
	}()
	code, err := options.PairingCode(prompt)
	cancelPrompt()
	if err != nil {
		select {
		case <-t.done:
			return t.exitError(ssh.target)
		default:
			return err
		}
	}
	defer clear(code)
	if len(code) != 6 {
		return fmt.Errorf("enter the six-digit code from the phone's pairing screen")
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return fmt.Errorf("enter the six-digit code from the phone's pairing screen")
		}
	}
	pairing, cancelPair := context.WithTimeout(ctx, 15*time.Second)
	defer cancelPair()
	if err := adb.pair(pairing, t.serial, code); err != nil {
		select {
		case <-t.done:
			return t.exitError(ssh.target)
		default:
			return err
		}
	}
	fmt.Fprintln(out, "Paired. Connecting to the separate Wireless debugging connection port.")
	return nil
}

func waitForDevice(ctx context.Context, adb adbClient, p profile.Profile, t *tunnel, connectOutput string) error {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	state := "missing"
	for {
		select {
		case <-t.done:
			return t.exitError(p.SSH)
		case <-ctx.Done():
			return adbConnectError(p, t, connectOutput, fmt.Errorf("device state %s: %w", state, ctx.Err()))
		case <-ticker.C:
			next, err := adb.deviceState(ctx, t.serial)
			if err != nil {
				return adbConnectError(p, t, connectOutput, err)
			}
			state = next
			switch state {
			case "device":
				return nil
			case "unauthorized":
				return fmt.Errorf("ADB device %s is unauthorized; check the registered public key or the phone's pairing", t.serial)
			case "missing":
				if strings.Contains(connectOutput, "failed to connect") ||
					strings.Contains(connectOutput, "unable to connect") {
					return adbConnectError(p, t, connectOutput, fmt.Errorf("no ADB transport"))
				}
			}
		}
	}
}

func adbConnectError(p profile.Profile, t *tunnel, output string, cause error) error {
	hint := "check that the AVD is running on the configured ADB port"
	if p.Kind == profile.Phone {
		hint = "check the phone's current IP and connection port in Wireless debugging, and server reachability"
	}
	diagnostic, _ := t.log.diagnostic()
	return fmt.Errorf("ADB connection %s failed (%w); %s. ADB: %s. SSH: %s",
		t.serial, cause, hint, printable(output), diagnostic)
}

func monitor(ctx context.Context, adb adbClient, p profile.Profile, t *tunnel) error {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	missed := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.done:
			if ctx.Err() != nil {
				return nil
			}
			return t.exitError(p.SSH)
		case <-ticker.C:
			check, cancel := context.WithTimeout(ctx, 2*time.Second)
			state, err := adb.deviceState(check, t.serial)
			cancel()
			if ctx.Err() != nil {
				return nil
			}
			if state == "device" {
				missed = 0
				continue
			}
			missed++
			if missed == 3 {
				if err != nil {
					return err
				}
				return adbConnectError(p, t, "", fmt.Errorf("device became %s", state))
			}
		}
	}
}
