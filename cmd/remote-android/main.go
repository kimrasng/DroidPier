package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"syscall"

	"droidpier/internal/client"
	"droidpier/internal/host"
	"droidpier/internal/link"
	"droidpier/internal/profile"
)

var version = "dev"

const help = `remote-android — use remote Android devices with Android Studio

Server (Ubuntu x86-64):
  remote-android host doctor
  remote-android avd create NAME [--api 35] [--image google_apis_playstore|google_apis] --adb-public-key PATH
  remote-android avd start NAME [--cold]
  remote-android avd status|stop NAME
  remote-android avd rekey NAME --adb-public-key PATH --wipe-data
  remote-android web --help

Development PC:
  remote-android join URL TOKEN [--adb PATH] [--name NAME] [--no-service]
  remote-android agent [--as emulator|device] [--log PATH]
  remote-android devices [--json [--watch]]
  remote-android device start|stop NAME [--json]
  remote-android device connect NAME [--as emulator|device] [--json]
  remote-android device disconnect NAME [--json]
  remote-android leave
  remote-android profile add NAME --ssh TARGET --avd-port PORT
  remote-android profile add NAME --ssh TARGET --phone IP --port PORT
  remote-android profile list | remove NAME
  remote-android connect NAME [--adb PATH] [--as emulator|device] [--pair-port PORT] [--port PORT] [--phone IP]
  remote-android pair NAME --pair-port PORT [--adb PATH]

  remote-android version

join links this PC to a web console with the install token shown there and
installs a background agent that keeps the assigned devices connected.
Pass --port for a phone's updated connection port. Pass both --phone and --port
if the IP also changed. --pair-port is the separate port shown with the pairing code.
AVDs appear in Android Studio as emulators (emulator-55xx) by default; --as device
uses an adb connect serial (127.0.0.1:PORT) instead.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	var reported reportedError
	if errors.As(err, &reported) {
		os.Exit(1)
	}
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
		switch {
		case len(args) == 2 && args[1] == "list":
			return listProfiles(out)
		case len(args) == 3 && args[1] == "remove":
			store, err := profile.Open()
			if err != nil {
				return err
			}
			return store.Remove(args[2])
		case len(args) >= 3 && args[1] == "add":
			return addProfile(args[2], args[3:], out)
		}
		return fmt.Errorf("usage: remote-android profile add NAME --ssh TARGET [--avd-port PORT | --phone IP --port PORT] | list | remove NAME")
	case "connect":
		if len(args) < 2 {
			return fmt.Errorf("usage: remote-android connect NAME [--adb PATH] [--pair-port PORT] [--port PORT] [--phone IP]")
		}
		return connect(ctx, args[1], args[2:], in, out, stderr)
	case "pair":
		if len(args) < 2 {
			return fmt.Errorf("usage: remote-android pair NAME --pair-port PORT [--adb PATH]")
		}
		return pair(ctx, args[1], args[2:], in, out, stderr)
	case "join":
		return join(ctx, args[1:], out)
	case "devices":
		return devices(ctx, args[1:], in, out)
	case "device":
		return device(ctx, args[1:], out)
	case "agent":
		return agent(ctx, args[1:], out)
	case "leave":
		if len(args) != 1 {
			return fmt.Errorf("usage: remote-android leave")
		}
		return link.Leave(ctx, out)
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
	mode := flags.String("as", client.ModeEmulator, "")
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
		Mode:     *mode,
		PairPort: *pairPort,
		PairingCode: func(ctx context.Context) ([]byte, error) {
			return readPairingCode(ctx, in, stderr)
		},
		Connected: func(string) {
			if p != saved {
				if err := store.Update(saved, p); err != nil {
					fmt.Fprintf(stderr, "Warning: connected, but the new phone endpoint was not saved: %v\n", err)
				}
			}
		},
	}
	return client.Connect(ctx, p, options, out, stderr)
}

func pair(ctx context.Context, name string, args []string, in *os.File, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("pair", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	adb := flags.String("adb", "", "")
	pairPort := flags.Int("pair-port", 0, "")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if *pairPort < 1 || *pairPort > 65535 {
		return fmt.Errorf("--pair-port must be between 1 and 65535")
	}
	store, err := profile.Open()
	if err != nil {
		return err
	}
	p, err := store.Get(name)
	if err != nil {
		return err
	}
	// Pairing does not take the connection lock, so it works while the agent retries the phone.
	return client.Pair(ctx, p, client.Options{
		ADBPath:  *adb,
		PairPort: *pairPort,
		PairingCode: func(ctx context.Context) ([]byte, error) {
			return readPairingCode(ctx, in, stderr)
		},
	}, out)
}

func join(ctx context.Context, args []string, out io.Writer) error {
	usage := fmt.Errorf("usage: remote-android join URL TOKEN [--adb PATH] [--name NAME] [--no-service]")
	if len(args) < 2 {
		return usage
	}
	flags := flag.NewFlagSet("join", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	adb := flags.String("adb", "", "")
	name := flags.String("name", "", "")
	noService := flags.Bool("no-service", false, "")
	if err := parseFlags(flags, args[2:]); err != nil {
		return err
	}
	return link.Join(ctx, args[0], args[1], link.JoinOptions{ADBPath: *adb, Name: *name, Service: !*noService}, out)
}

func agent(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("agent", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	logPath := flags.String("log", "", "")
	mode := flags.String("as", client.ModeEmulator, "")
	if err := parseFlags(flags, args); err != nil {
		return fmt.Errorf("usage: remote-android agent [--as emulator|device] [--log PATH]")
	}
	if *logPath != "" {
		// Scheduled Tasks have no output stream; start a fresh log when it grows large.
		if info, err := os.Stat(*logPath); err == nil && info.Size() > 10<<20 {
			_ = os.Remove(*logPath)
		}
		file, err := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer file.Close()
		out = file
	}
	return link.RunAgent(ctx, out, link.AgentOptions{Mode: *mode})
}

func listProfiles(out io.Writer) error {
	store, err := profile.Open()
	if err != nil {
		return err
	}
	profiles, err := store.List()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(profiles))
	for name := range profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		p := profiles[name]
		target := fmt.Sprintf("127.0.0.1:%d", p.Port)
		if p.Kind == profile.Phone {
			target = net.JoinHostPort(p.Phone, strconv.Itoa(p.Port))
		}
		managed := ""
		if p.Managed {
			managed = " (web)"
		}
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s via %s%s\n", name, p.Kind, target, p.SSH, managed); err != nil {
			return err
		}
	}
	return nil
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
