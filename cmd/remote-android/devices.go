package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"droidpier/internal/client"
	"droidpier/internal/link"
)

// reportedError has already been written to stdout as JSON.
type reportedError struct{ error }

// fail writes err in the CLI contract's JSON shape when asked to.
func fail(out io.Writer, asJSON bool, err error) error {
	if !asJSON || err == nil {
		return err
	}
	_ = json.NewEncoder(out).Encode(link.Classify(err))
	return reportedError{err}
}

func devices(ctx context.Context, args []string, in *os.File, out io.Writer) error {
	flags := flag.NewFlagSet("devices", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "")
	watch := flags.Bool("watch", false, "")
	if err := parseFlags(flags, args); err != nil || (*watch && !*asJSON) {
		return fmt.Errorf("usage: remote-android devices [--json [--watch]]")
	}
	if *watch {
		// The stream ends when the consumer closes stdin or sends SIGTERM.
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			_, _ = io.Copy(io.Discard, in)
			cancel()
		}()
		return fail(out, true, link.WatchDevices(ctx, out))
	}
	snap, err := link.Devices(ctx)
	if err != nil {
		return fail(out, *asJSON, err)
	}
	if *asJSON {
		return json.NewEncoder(out).Encode(snap)
	}
	agent := "not running"
	if snap.Agent.Running {
		agent = "running"
	}
	fmt.Fprintf(out, "%s as %s · agent %s\n", snap.Server, snap.User, agent)
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tKIND\tSTATE\tSERIAL\tMESSAGE")
	for _, d := range snap.Devices {
		serial := d.Serial
		if !d.Connected {
			serial = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", d.Name, d.Kind, d.State, serial, d.Message)
	}
	return w.Flush()
}

func device(ctx context.Context, args []string, out io.Writer) error {
	usage := fmt.Errorf("usage: remote-android device start|stop|connect|disconnect NAME [--as emulator|device] [--json]")
	if len(args) < 2 {
		return usage
	}
	op, name := args[0], args[1]
	flags := flag.NewFlagSet("device", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "")
	mode := flags.String("as", "", "")
	if err := parseFlags(flags, args[2:]); err != nil {
		return usage
	}
	if *mode != "" && (op != "connect" || (*mode != client.ModeEmulator && *mode != client.ModeDevice)) {
		return fail(out, *asJSON, &link.CLIError{Code: "invalid", Message: "--as emulator|device only applies to device connect"})
	}
	var result link.DeviceResult
	var err error
	switch op {
	case "start", "stop":
		result, err = link.SetAVDState(ctx, name, op)
	case "connect", "disconnect":
		result, err = link.ControlDevice(ctx, op, name, *mode)
	default:
		return usage
	}
	if err != nil {
		return fail(out, *asJSON, err)
	}
	if *asJSON {
		return json.NewEncoder(out).Encode(result)
	}
	if result.Device != nil {
		_, err = fmt.Fprintf(out, "%s: %s (connected: %t %s)\n", result.Device.Name, result.Device.State, result.Device.Connected, result.Device.Serial)
	}
	return err
}
