package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"droidpier/internal/client"
	"droidpier/internal/host"
	"droidpier/internal/profile"
)

var version = "dev"

const help = `remote-android — use remote Android devices with Android Studio

Server (Ubuntu x86-64):
  remote-android host doctor
  remote-android avd create NAME [--api 35] --adb-public-key PATH
  remote-android avd start|status|stop NAME
  remote-android web --help

Development PC:
  remote-android profile add NAME --ssh TARGET --avd-port PORT
  remote-android profile add NAME --ssh TARGET --phone IP --port PORT
  remote-android connect NAME [--adb PATH] [--pair-port PORT] [--port PORT] [--phone IP]

  remote-android version

Pass --port for a phone's updated connection port. Pass both --phone and --port
if the IP also changed. --pair-port is the separate port shown with the pairing code.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, in *os.File, out, stderr io.Writer) error {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help")) {
		_, err := io.WriteString(out, help)
		return err
	}
	switch args[0] {
	case "web":
		return runWeb(ctx, args[1:], out, stderr)
	case "version", "--version":
		if len(args) != 1 {
			return fmt.Errorf("usage: remote-android version")
		}
		_, err := fmt.Fprintf(out, "remote-android %s\n", version)
		return err
	case "host", "avd":
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			_, err := io.WriteString(out, help)
			return err
		}
		return host.Run(ctx, args, in, out, stderr)
	case "profile":
		if len(args) < 3 || args[1] != "add" {
			return fmt.Errorf("usage: remote-android profile add NAME --ssh TARGET [--avd-port PORT | --phone IP --port PORT]")
		}
		return addProfile(args[2], args[3:], out)
	case "connect":
		if len(args) < 2 {
			return fmt.Errorf("usage: remote-android connect NAME [--adb PATH] [--pair-port PORT] [--port PORT] [--phone IP]")
		}
		return connect(ctx, args[1], args[2:], in, out, stderr)
	default:
		return fmt.Errorf("unknown command %q; use remote-android --help", args[0])
	}
}

func addProfile(name string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("profile add", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	ssh := flags.String("ssh", "", "")
	avdPort := flags.Int("avd-port", 0, "")
	phone := flags.String("phone", "", "")
	phonePort := flags.Int("port", 0, "")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	p := profile.Profile{Name: name, SSH: *ssh}
	switch {
	case supplied(flags, "avd-port") && !supplied(flags, "phone") && !supplied(flags, "port"):
		p.Kind, p.Port = profile.AVD, *avdPort
	case !supplied(flags, "avd-port") && supplied(flags, "phone") && supplied(flags, "port"):
		p.Kind, p.Phone, p.Port = profile.Phone, *phone, *phonePort
	default:
		return fmt.Errorf("use --avd-port PORT for an AVD or --phone IP --port PORT for a phone")
	}
	store, err := profile.Open()
	if err != nil {
		return err
	}
	if err := store.Add(p); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Saved %s profile %s.\n", p.Kind, p.Name)
	return err
}

func connect(ctx context.Context, name string, args []string, in *os.File, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("connect", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	adb := flags.String("adb", "", "")
	pairPort := flags.Int("pair-port", 0, "")
	port := flags.Int("port", 0, "")
	phone := flags.String("phone", "", "")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if supplied(flags, "adb") && *adb == "" {
		return fmt.Errorf("--adb requires an SDK Platform-Tools executable path")
	}
	store, err := profile.Open()
	if err != nil {
		return err
	}
	unlock, err := store.LockConnection(name)
	if err != nil {
		return err
	}
	defer unlock()
	saved, err := store.Get(name)
	if err != nil {
		return err
	}
	p := saved
	hasPhone := supplied(flags, "phone")
	hasPort := supplied(flags, "port")
	hasPairPort := supplied(flags, "pair-port")
	if saved.Kind != profile.Phone && (hasPhone || hasPort || hasPairPort) {
		return fmt.Errorf("--phone, --port and --pair-port can only be used with a phone profile")
	}
	if hasPhone && !hasPort {
		return fmt.Errorf("--phone requires the current connection --port")
	}
	if hasPhone {
		p.Phone = *phone
	}
	if hasPort {
		p.Port = *port
	}
	if hasPairPort && (*pairPort < 1 || *pairPort > 65535) {
		return fmt.Errorf("--pair-port must be between 1 and 65535")
	}
	options := client.Options{
		ADBPath:  *adb,
		PairPort: *pairPort,
		PairingCode: func(ctx context.Context) ([]byte, error) {
			return readPairingCode(ctx, in, stderr)
		},
		Connected: func() {
			if p != saved {
				if err := store.Update(saved, p); err != nil {
					fmt.Fprintf(stderr, "Warning: connected, but the new phone endpoint was not saved: %v\n", err)
				}
			}
		},
	}
	return client.Connect(ctx, p, options, out, stderr)
}

func parseFlags(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}

func supplied(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(f *flag.Flag) {
		found = found || f.Name == name
	})
	return found
}
