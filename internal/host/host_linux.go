//go:build linux

package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gofrs/flock"
)

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$`)

type config struct {
	Name        string `json:"name"`
	API         int    `json:"api"`
	ConsolePort int    `json:"console_port"`
	SDK         string `json:"sdk"`
	// Image is the system image variant. Registrations without it use google_apis.
	Image string `json:"image,omitempty"`
}

type app struct {
	ctx            context.Context
	in             io.Reader
	out, err       io.Writer
	root, units    string
	nonInteractive bool
}

// Run handles host doctor and avd lifecycle commands. The internal _exec command
// is exclusively the fixed systemd entrypoint, not an arbitrary command runner.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) < 2 {
		return errors.New("usage: host doctor | avd create|start|status|stop|rekey NAME")
	}
	a, err := newApp(ctx, stdin, stdout, stderr)
	if err != nil {
		return err
	}
	if args[0] == "host" && args[1] == "doctor" && len(args) == 2 {
		return a.doctor()
	}
	if args[0] != "avd" {
		return errors.New("usage: host doctor | avd create|start|status|stop|rekey NAME")
	}
	if len(args) < 3 || !validName.MatchString(args[2]) {
		return errors.New("AVD name must be 1-48 ASCII letters, digits, underscores or hyphens, beginning with a letter or digit")
	}
	name := args[2]
	switch args[1] {
	case "create":
		return a.create(name, args[3:])
	case "rekey":
		return a.rekey(name, args[3:])
	case "start":
		switch {
		case len(args) == 3:
			return a.start(name, false)
		case len(args) == 4 && args[3] == "--cold":
			return a.start(name, true)
		}
		return errors.New("usage: avd start NAME [--cold]")
	case "status", "stop", "_exec":
		if len(args) != 3 {
			return errors.New("unexpected arguments")
		}
		switch args[1] {
		case "status":
			return a.status(name)
		case "stop":
			return a.stop(name)
		default:
			return a.launch(name)
		}
	}
	return errors.New("usage: avd create|start|status|stop|rekey NAME")
}

func newApp(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) (*app, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	conf := os.Getenv("XDG_CONFIG_HOME")
	if conf == "" {
		conf = filepath.Join(home, ".config")
	}
	if !filepath.IsAbs(data) || !filepath.IsAbs(conf) {
		return nil, errors.New("XDG data and config directories must be absolute")
	}
	return &app{ctx: ctx, in: stdin, out: stdout, err: stderr, root: filepath.Join(data, "droidpier", "avds"), units: filepath.Join(conf, "systemd", "user")}, nil
}

func sdkRoot() string {
	for _, s := range []string{os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT")} {
		if s != "" {
			p, _ := filepath.Abs(s)
			return p
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Android", "Sdk")
}

func sdkTool(sdk string, components ...string) (string, error) {
	p := filepath.Join(append([]string{sdk}, components...)...)
	st, err := os.Stat(p)
	if err != nil || st.IsDir() || st.Mode()&0111 == 0 {
		return "", fmt.Errorf("SDK tool missing or not executable: %s (install Android SDK command-line tools, emulator and platform-tools)", p)
	}
	return p, nil
}

func (a *app) command(env []string, exe string, args ...string) error {
	return a.commandInput(a.in, env, exe, args...)
}

func (a *app) commandInput(in io.Reader, env []string, exe string, args ...string) error {
	c := exec.CommandContext(a.ctx, exe, args...)
	c.WaitDelay = 2 * time.Second
	if a.nonInteractive {
		// SDK launch scripts can spawn Java. Keep web-job cancellation scoped
		// to this command and its children, including during server shutdown.
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		c.Cancel = func() error {
			err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
			if errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			}
			return err
		}
	}
	c.Stdin = in
	c.Stdout = a.out
	c.Stderr = a.err
	if env != nil {
		c.Env = env
	}
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(exe), err)
	}
	return nil
}

func (a *app) doctor() error {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	fmt.Fprintf(a.out, "OS: %s/%s (target: Ubuntu 24.04 x86-64)\n", runtime.GOOS, runtime.GOARCH)
	if b, e := os.ReadFile("/etc/os-release"); e == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "PRETTY_NAME=") {
				fmt.Fprintf(a.out, "Distribution: %s\n", strings.Trim(strings.TrimPrefix(l, "PRETTY_NAME="), `"`))
				break
			}
		}
	}
	f, e := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if e != nil {
		fmt.Fprintf(a.out, "KVM: unavailable or not readable/writable: %v; enable virtualization and grant this user /dev/kvm access (usually the kvm group)\n", e)
	} else {
		f.Close()
		fmt.Fprintln(a.out, "KVM: /dev/kvm readable and writable")
	}
	sdk := sdkRoot()
	fmt.Fprintf(a.out, "SDK: %s\n", sdk)
	for _, p := range [][]string{{"cmdline-tools", "latest", "bin", "sdkmanager"}, {"cmdline-tools", "latest", "bin", "avdmanager"}, {"emulator", "emulator"}, {"platform-tools", "adb"}} {
		t, e := sdkTool(sdk, p...)
		if e != nil {
			fmt.Fprintf(a.out, "SDK: %v\n", e)
		} else {
			fmt.Fprintf(a.out, "SDK tool: %s\n", t)
		}
	}
	if emulator, err := sdkTool(sdk, "emulator", "emulator"); err == nil {
		output, err := exec.CommandContext(ctx, emulator, "-accel-check").CombinedOutput()
		if err != nil {
			fmt.Fprintf(a.out, "Emulator acceleration check failed: %s (%v)\n", strings.TrimSpace(string(output)), err)
		} else {
			fmt.Fprintf(a.out, "Emulator acceleration check: %s\n", strings.TrimSpace(string(output)))
		}
	}
	for _, tool := range []string{"ssh", "sshd", "systemctl", "loginctl"} {
		p, e := exec.LookPath(tool)
		if e != nil {
			fmt.Fprintf(a.out, "%s: not found\n", tool)
		} else {
			fmt.Fprintf(a.out, "%s: %s\n", tool, p)
		}
	}
	u, e := user.Current()
	if e == nil {
		c := exec.CommandContext(ctx, "loginctl", "show-user", u.Uid, "-p", "Linger", "--value")
		b, e := c.Output()
		if e != nil {
			fmt.Fprintln(a.out, "Linger: unknown; check loginctl show-user $USER -p Linger")
		} else {
			fmt.Fprintf(a.out, "Linger: %s (enable with loginctl enable-linger USER for logout persistence)\n", strings.TrimSpace(string(b)))
		}
	}
	if output, err := exec.CommandContext(ctx, "systemctl", "is-active", "ssh.service").Output(); len(output) != 0 {
		fmt.Fprintf(a.out, "SSH service: %s\n", strings.TrimSpace(string(output)))
	} else {
		fmt.Fprintf(a.out, "SSH service state unavailable; check systemctl status ssh.service (%v)\n", err)
	}
	return nil
}

func (a *app) lock() (func(), error) {
	if err := os.MkdirAll(a.root, 0700); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(a.root, ".lock"))
	locked, err := lock.TryLockContext(a.ctx, 100*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("lock AVD registrations: %w", err)
	}
	if !locked {
		return nil, errors.New("AVD registrations are busy")
	}
	return func() { _ = lock.Close() }, nil
}

func envFor(dir, sdk string) []string {
	// Strip inherited Android and HOME overrides: emulator must see only this
	// AVD's public key, not the host user's ADB key.
	var env []string
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch k {
		case "HOME", "ANDROID_USER_HOME", "ANDROID_SDK_HOME", "ANDROID_AVD_HOME",
			"ANDROID_EMULATOR_HOME", "ANDROID_HOME", "ANDROID_SDK_ROOT", "ADB_VENDOR_KEYS",
			"ADB_SERVER_SOCKET", "ANDROID_ADB_SERVER_ADDRESS", "ANDROID_ADB_SERVER_PORT":
			continue
		}
		env = append(env, v)
	}
	androidHome := filepath.Join(dir, ".android")
	return append(env, "HOME="+dir, "ANDROID_USER_HOME="+androidHome, "ANDROID_EMULATOR_HOME="+androidHome,
		"ANDROID_SDK_HOME="+dir, "ANDROID_AVD_HOME="+filepath.Join(dir, "avd"), "ANDROID_HOME="+sdk, "ANDROID_SDK_ROOT="+sdk)
}

func validateKey(path string) ([]byte, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, fmt.Errorf("read public key: %w", e)
	}
	return NormalizePublicKey(b)
}

func freePair(p int) bool {
	a, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", p))
	if e != nil {
		return false
	}
	defer a.Close()
	b, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", p+1))
	if e != nil {
		return false
	}
	b.Close()
	return true
}

func (a *app) create(name string, args []string) (ret error) {
	api := 35
	key := ""
	image := DefaultImage
	for i := 0; i < len(args); i++ {
		if i+1 >= len(args) {
			return errors.New("usage: avd create NAME [--api 35] [--image google_apis_playstore|google_apis] --adb-public-key PATH")
		}
		switch args[i] {
		case "--api":
			n, e := strconv.Atoi(args[i+1])
			if e != nil || n < 21 || n > 100 {
				return errors.New("invalid API level")
			}
			api = n
		case "--adb-public-key":
			key = args[i+1]
		case "--image":
			image = args[i+1]
			if !ValidImage(image) {
				return fmt.Errorf("unsupported image %q: use google_apis or google_apis_playstore", image)
			}
		default:
			return fmt.Errorf("unknown option: %s", args[i])
		}
		i++
	}
	if key == "" {
		return errors.New("--adb-public-key is required")
	}
	pub, e := validateKey(key)
	if e != nil {
		return e
	}
	return a.createWithKey(name, api, image, pub)
}

func (a *app) createWithKey(name string, api int, image string, pub []byte) (ret error) {
	unlock, e := a.lock()
	if e != nil {
		return e
	}
	defer unlock()
	dir := filepath.Join(a.root, name)
	unit := filepath.Join(a.units, "droidpier-"+name+".service")
	if _, e = os.Lstat(dir); e == nil {
		return fmt.Errorf("AVD %q already exists or is incomplete at %s; inspect before removing it", name, dir)
	} else if !os.IsNotExist(e) {
		return e
	}
	if _, e = os.Lstat(unit); e == nil {
		return fmt.Errorf("service already exists: %s", unit)
	} else if !os.IsNotExist(e) {
		return e
	}
	used := map[int]bool{}
	entries, e := os.ReadDir(a.root)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		c, e := a.load(entry.Name())
		if e != nil {
			return fmt.Errorf("cannot allocate safely: inspect incomplete or invalid AVD %s: %w", entry.Name(), e)
		}
		used[c.ConsolePort] = true
	}
	port := 0
	for p := 5554; p <= 5680; p += 2 {
		if !used[p] && freePair(p) {
			port = p
			break
		}
	}
	if port == 0 {
		return errors.New("no available emulator port pair in 5554-5681; stop conflicting processes")
	}
	sdk := sdkRoot()
	manager, e := sdkTool(sdk, "cmdline-tools", "latest", "bin", "sdkmanager")
	if e != nil {
		return e
	}
	avdm, e := sdkTool(sdk, "cmdline-tools", "latest", "bin", "avdmanager")
	if e != nil {
		return e
	}
	pkg := imagePackage(api, image)
	fmt.Fprintf(a.out, "Installing SDK packages: emulator, platform-tools, %s (accept licenses if prompted)\n", pkg)
	if e = a.command(nil, manager, "--sdk_root="+sdk, "emulator", "platform-tools", pkg); e != nil {
		return fmt.Errorf("SDK install failed; check network and run sdkmanager --licenses: %w", e)
	}
	if e = os.Mkdir(dir, 0700); e != nil {
		return e
	}
	createdUnit := false
	defer func() {
		if ret != nil {
			if createdUnit {
				os.Remove(unit)
			}
			os.RemoveAll(dir)
		}
	}()
	for _, p := range []string{filepath.Join(dir, ".android"), filepath.Join(dir, "avd")} {
		if e = os.MkdirAll(p, 0700); e != nil {
			return e
		}
	}
	if e = os.WriteFile(filepath.Join(dir, ".android", "adbkey.pub"), pub, 0600); e != nil {
		return e
	}
	// avdmanager asks about a custom hardware profile; answer it here instead
	// of forwarding the caller's stdin, which may be closed or not a terminal.
	if e = a.commandInput(strings.NewReader("no\n"), envFor(dir, sdk), avdm, "create", "avd", "--name", name, "--package", pkg, "--path", filepath.Join(dir, "device.avd")); e != nil {
		return fmt.Errorf("AVD creation failed; check the Android SDK image and avdmanager installation: %w", e)
	}
	c := config{Name: name, API: api, ConsolePort: port, SDK: sdk, Image: image}
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	if e = atomicFile(filepath.Join(dir, "config.json"), append(b, '\n'), 0600); e != nil {
		return e
	}
	if e = os.MkdirAll(a.units, 0700); e != nil {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	exe, e = filepath.Abs(exe)
	if e != nil {
		return e
	}
	dataHome := filepath.Dir(filepath.Dir(a.root))
	configHome := filepath.Dir(filepath.Dir(a.units))
	if strings.ContainsAny(exe+dataHome+configHome, "\r\n\x00") {
		return errors.New("executable or XDG path contains unsupported control characters")
	}
	// systemd uses its own quoting syntax, not shell quoting.
	quote := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace(s) + `"`
	}
	content := "[Unit]\nDescription=DroidPier AVD " + name + "\n[Service]\nType=exec\nEnvironment=" + quote("XDG_DATA_HOME="+dataHome) + " " + quote("XDG_CONFIG_HOME="+configHome) + "\nExecStart=" + quote(exe) + " avd _exec " + name + "\nRestart=no\nTimeoutStopSec=120\n[Install]\nWantedBy=default.target\n"
	f, e := os.OpenFile(unit, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	createdUnit = true
	_, e = io.WriteString(f, content)
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = a.command(nil, "systemctl", "--user", "daemon-reload"); e != nil {
		return fmt.Errorf("systemd user manager unavailable; check your user session and linger: %w", e)
	}
	fmt.Fprintf(a.out, "Created: %s\nImage: %s\nConsole port: %d\nADB port: %d\nData: %s\nService: droidpier-%s.service\n%s\n", name, pkg, port, port+1, dir, name, authNotice(image))
	return nil
}

func atomicFile(path string, b []byte, mode os.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".config-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(mode); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}

func (a *app) load(name string) (config, error) {
	var c config
	if !validName.MatchString(name) {
		return c, errors.New("invalid AVD name")
	}
	b, e := os.ReadFile(filepath.Join(a.root, name, "config.json"))
	if e != nil {
		return c, e
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return c, e
	}
	if c.Image == "" {
		c.Image = legacyImage
	}
	if c.Name != name || c.API < 21 || c.API > 100 || c.ConsolePort < 5554 || c.ConsolePort > 5680 || c.ConsolePort%2 != 0 || !filepath.IsAbs(c.SDK) || !ValidImage(c.Image) {
		return c, errors.New("invalid AVD registration")
	}
	return c, nil
}

func unitName(name string) string { return "droidpier-" + name + ".service" }

// coldBootFlag asks the next _exec to ignore the quick-boot snapshot once.
const coldBootFlag = "cold-boot"

func (a *app) active(name string) bool {
	return exec.CommandContext(a.ctx, "systemctl", "--user", "is-active", "--quiet", unitName(name)).Run() == nil
}

func (a *app) start(name string, cold bool) error {
	unlock, e := a.lock()
	if e != nil {
		return e
	}
	defer unlock()
	c, e := a.load(name)
	if e != nil {
		return fmt.Errorf("AVD %s: %w", name, e)
	}
	active := a.active(name)
	if cold && active {
		return fmt.Errorf("AVD %s is running; stop it before a cold boot", name)
	}
	if !active && !freePair(c.ConsolePort) {
		return fmt.Errorf("port pair %d/%d is in use; stop the conflicting process and retry", c.ConsolePort, c.ConsolePort+1)
	}
	if cold {
		if e = os.WriteFile(filepath.Join(a.root, name, coldBootFlag), nil, 0600); e != nil {
			return e
		}
	}
	if e = a.command(nil, "systemctl", "--user", "start", unitName(name)); e != nil {
		return e
	}
	return a.status(name)
}

func (a *app) snapshotPath(name string) string {
	return filepath.Join(a.root, name, "device.avd", "snapshots", "default_boot")
}
func (a *app) status(name string) error {
	c, e := a.load(name)
	if e != nil {
		return fmt.Errorf("AVD %s: %w", name, e)
	}
	cmd := exec.CommandContext(a.ctx, "systemctl", "--user", "is-active", unitName(name))
	b, e := cmd.Output()
	state := strings.TrimSpace(string(b))
	if state == "" {
		state = "unknown"
	}
	boot := "unknown (not verified)"
	if state == "inactive" || state == "failed" {
		boot = "not running"
	}
	snapshot := "none; the next start is a cold boot"
	if _, err := os.Stat(a.snapshotPath(name)); err == nil {
		snapshot = "default_boot (quick boot; use avd start " + name + " --cold to ignore it once)"
	}
	fmt.Fprintf(a.out, "AVD: %s\nImage: %s\nService: %s\nBoot: %s\nSnapshot: %s\nConsole port: %d\nADB port: %d\nData: %s\nLogs: journalctl --user -u %s\n%s\n", name, imagePackage(c.API, c.Image), state, boot, snapshot, c.ConsolePort, c.ConsolePort+1, filepath.Join(a.root, name), unitName(name), authNotice(c.Image))
	if state == "unknown" {
		if e == nil {
			return errors.New("systemd returned no service state")
		}
		return fmt.Errorf("cannot determine systemd service state: %w", e)
	}
	return nil
}
func (a *app) stop(name string) error {
	if _, e := a.load(name); e != nil {
		return fmt.Errorf("AVD %s: %w", name, e)
	}
	if e := a.command(nil, "systemctl", "--user", "stop", unitName(name)); e != nil {
		return e
	}
	fmt.Fprintf(a.out, "Stopped: %s; guest state saved to the quick-boot snapshot, data preserved at %s\n", name, filepath.Join(a.root, name))
	return nil
}

// rekey replaces the AVD's ADB public key. The guest copies the key into
// /data only on its first boot, so userdata and snapshots are wiped.
func (a *app) rekey(name string, args []string) error {
	key, wipe := "", false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--adb-public-key" && i+1 < len(args):
			key = args[i+1]
			i++
		case args[i] == "--wipe-data":
			wipe = true
		default:
			return errors.New("usage: avd rekey NAME --adb-public-key PATH --wipe-data")
		}
	}
	if key == "" || !wipe {
		return errors.New("usage: avd rekey NAME --adb-public-key PATH --wipe-data (the AVD's apps and data are erased)")
	}
	pub, e := validateKey(key)
	if e != nil {
		return e
	}
	return a.rekeyWithKey(name, pub)
}

func (a *app) rekeyWithKey(name string, pub []byte) error {
	unlock, e := a.lock()
	if e != nil {
		return e
	}
	if _, e = a.load(name); e != nil {
		unlock()
		return fmt.Errorf("AVD %s: %w", name, e)
	}
	wasActive := a.active(name)
	if e = a.command(nil, "systemctl", "--user", "stop", unitName(name)); e != nil {
		unlock()
		return e
	}
	dir := filepath.Join(a.root, name)
	images, e := filepath.Glob(filepath.Join(dir, "device.avd", "userdata-qemu.img*"))
	if e == nil {
		for _, path := range append(images, filepath.Join(dir, "device.avd", "snapshots")) {
			if e = os.RemoveAll(path); e != nil {
				break
			}
		}
	}
	if e == nil {
		e = atomicFile(filepath.Join(dir, ".android", "adbkey.pub"), pub, 0600)
	}
	unlock()
	if e != nil {
		return fmt.Errorf("rekey %s: %w", name, e)
	}
	fmt.Fprintf(a.out, "Rekeyed: %s; userdata and snapshots were erased and the new key applies on the next (first) boot\n", name)
	if wasActive {
		return a.start(name, false)
	}
	return nil
}
func (a *app) launch(name string) error {
	c, e := a.load(name)
	if e != nil {
		return e
	}
	emulator, e := sdkTool(c.SDK, "emulator", "emulator")
	if e != nil {
		return e
	}
	dir := filepath.Join(a.root, name)
	key, e := os.ReadFile(filepath.Join(dir, ".android", "adbkey.pub"))
	if e != nil {
		return fmt.Errorf("missing isolated public key: %w", e)
	}
	cold := false
	if e = os.Remove(filepath.Join(dir, coldBootFlag)); e == nil {
		cold = true
	}
	args, e := emulatorArgs(emulator, c, key, cold)
	if e != nil {
		return e
	}
	fmt.Fprintln(a.err, authNotice(c.Image))
	// Replace the service entrypoint so systemd signals the emulator directly.
	return syscall.Exec(emulator, args, envFor(dir, c.SDK))
}

// emulatorArgs builds the headless emulator command line. The emulator only
// forwards androidboot.qemu.adb.pubkey itself when a private adbkey exists,
// which DroidPier never stores, so the public key is passed explicitly. The
// guest stores that single key on its first boot only: one AVD, one ADB key.
//
// Quick boot stays enabled: on SIGTERM the emulator saves the default_boot
// snapshot, which also preserves writes the guest has not flushed yet.
func emulatorArgs(emulator string, c config, key []byte, cold bool) ([]string, error) {
	token, err := PublicKeyToken(key)
	if err != nil {
		return nil, fmt.Errorf("isolated public key: %w", err)
	}
	args := []string{emulator, "-avd", c.Name, "-ports", fmt.Sprintf("%d,%d", c.ConsolePort, c.ConsolePort+1),
		"-no-window", "-no-audio", "-no-boot-anim", "-accel", "on", "-gpu", "software",
		"-append-userspace-opt", "androidboot.qemu.adb.pubkey=" + token}
	if cold {
		args = append(args, "-no-snapshot-load")
	}
	return args, nil
}
