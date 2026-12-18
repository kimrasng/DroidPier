package client

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const adbServerAddress = "127.0.0.1:5037"

type adbClient struct {
	path    string
	version int
}

func openADB(ctx context.Context, explicit string) (adbClient, error) {
	for _, key := range []string{"ADB_SERVER_SOCKET", "ANDROID_ADB_SERVER_ADDRESS", "ANDROID_ADB_SERVER_PORT"} {
		if os.Getenv(key) != "" {
			return adbClient{}, fmt.Errorf("%s overrides the local ADB server; unset it for this command and use Android Studio's default local server", key)
		}
	}
	path, err := findADB(explicit)
	if err != nil {
		return adbClient{}, err
	}
	a := adbClient{path: path}
	output, err := a.run(ctx, nil, "version") // Does not connect to the running server.
	if err != nil {
		return adbClient{}, fmt.Errorf("check ADB at %s: %s: %w", path, printable(output), err)
	}
	for line := range strings.SplitSeq(output, "\n") {
		version, ok := strings.CutPrefix(strings.TrimSpace(line), "Android Debug Bridge version 1.0.")
		if ok {
			if a.version, err = strconv.Atoi(version); err == nil && a.version > 0 {
				return a, nil
			}
			break
		}
	}
	return adbClient{}, fmt.Errorf("could not read the ADB protocol version at %s; use Android Studio's SDK Platform-Tools", path)
}

func findADB(explicit string) (string, error) {
	if explicit != "" {
		path, err := filepath.Abs(explicit)
		if err != nil {
			return "", fmt.Errorf("resolve --adb: %w", err)
		}
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("--adb does not point to a regular file: %s", path)
		}
		return path, nil
	}
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	var roots []string
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if sdk := os.Getenv(key); sdk != "" {
			roots = append(roots, sdk)
		}
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			roots = append(roots, filepath.Join(local, "Android", "Sdk"))
		}
	case "darwin":
		if home != "" {
			roots = append(roots, filepath.Join(home, "Library", "Android", "sdk"))
		}
	default:
		if home != "" {
			roots = append(roots, filepath.Join(home, "Android", "Sdk"))
		}
	}
	for _, root := range roots {
		path, err := filepath.Abs(filepath.Join(root, "platform-tools", name))
		if err != nil {
			continue
		}
		if path, err := exec.LookPath(path); err == nil {
			return path, nil
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("ADB not found; install SDK Platform-Tools and pass --adb with the executable Android Studio uses")
}

// ADBPublicKey returns the selected adb executable and the public key of its
// user key pair, starting the local ADB server once to generate it if needed.
func ADBPublicKey(ctx context.Context, explicit string) (string, []byte, error) {
	a, err := openADB(ctx, explicit)
	if err != nil {
		return "", nil, err
	}
	dir := os.Getenv("ANDROID_USER_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", nil, err
		}
		dir = filepath.Join(home, ".android")
	}
	path := filepath.Join(dir, "adbkey.pub")
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if _, err := a.checkServer(ctx); err != nil {
			return "", nil, err
		}
		if output, err := a.run(ctx, nil, "start-server"); err != nil {
			return "", nil, fmt.Errorf("start the local ADB server: %s: %w", printable(output), err)
		}
		key, err = os.ReadFile(path)
	}
	if err != nil {
		return "", nil, fmt.Errorf("read the ADB public key %s: %w", path, err)
	}
	return a.path, key, nil
}

func (a adbClient) run(ctx context.Context, input io.Reader, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, a.path, args...)
	cmd.Stdin = input
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		return strings.EqualFold(key, "ADB_TRACE")
	})
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func (a adbClient) checkServer(ctx context.Context) (bool, error) {
	running, version, err := readADBServerVersion(ctx, adbServerAddress)
	if err != nil {
		return false, fmt.Errorf("inspect the local ADB server: %w", err)
	}
	if running && version != a.version {
		return false, fmt.Errorf("ADB at %s uses protocol %d, but the running server uses %d; select Android Studio's adb with --adb (the server was left running)", a.path, a.version, version)
	}
	return running, nil
}

// Query host:version directly; even a read-only adb CLI command can replace an
// incompatible running server before issuing the requested operation.
func readADBServerVersion(ctx context.Context, address string) (bool, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if isConnectionRefused(err) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return false, 0, err
	}
	if _, err := io.WriteString(conn, "000chost:version"); err != nil {
		return false, 0, err
	}
	var header [8]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return false, 0, err
	}
	size, err := strconv.ParseUint(string(header[4:]), 16, 8)
	if string(header[:4]) != "OKAY" || err != nil || size != 4 {
		return false, 0, fmt.Errorf("unrecognized host:version response")
	}
	var response [4]byte
	if _, err := io.ReadFull(conn, response[:]); err != nil {
		return false, 0, err
	}
	version, err := strconv.ParseUint(string(response[:]), 16, 16)
	return true, int(version), err
}

func (a adbClient) serialExists(ctx context.Context, serial string) (bool, error) {
	running, err := a.checkServer(ctx)
	if err != nil || !running {
		return false, err
	}
	output, err := a.run(ctx, nil, "devices")
	if err != nil {
		return false, fmt.Errorf("list local ADB devices: %s: %w", printable(output), err)
	}
	for line := range strings.SplitSeq(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == serial {
			return true, nil
		}
	}
	return false, nil
}

func (a adbClient) pair(ctx context.Context, serial string, code []byte) error {
	if _, err := a.checkServer(ctx); err != nil {
		return err
	}
	input := io.MultiReader(bytes.NewReader(code), strings.NewReader("\n"))
	output, err := a.run(ctx, input, "pair", serial)
	// Pairing output isn't included in diagnostics: it can carry sensitive data.
	if err != nil || !strings.Contains(output, "Successfully paired") {
		if ctx.Err() != nil {
			return fmt.Errorf("ADB pairing: %w", ctx.Err())
		}
		return fmt.Errorf("ADB pairing failed; confirm the SSH server can reach the pairing port and request a fresh code")
	}
	return nil
}

func (a adbClient) deviceState(ctx context.Context, serial string) (string, error) {
	running, err := a.checkServer(ctx)
	if err != nil {
		return "", err
	}
	if !running {
		return "missing", nil
	}
	output, err := a.run(ctx, nil, "-s", serial, "get-state")
	output = strings.TrimSpace(output)
	switch {
	case err == nil && output == "device":
		return "device", nil
	case strings.Contains(output, "unauthorized"):
		return "unauthorized", nil
	case strings.Contains(output, "offline"):
		return "offline", nil
	case ctx.Err() != nil:
		return "", ctx.Err()
	default:
		return "missing", nil
	}
}

func (a adbClient) disconnect(ctx context.Context, serial string) error {
	running, err := a.checkServer(ctx)
	if err != nil || !running {
		return err
	}
	if _, err := a.run(ctx, nil, "disconnect", serial); err != nil {
		return fmt.Errorf("disconnect %s: %w", serial, err)
	}
	return nil
}
