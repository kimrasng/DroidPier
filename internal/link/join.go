package link

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"droidpier/internal/client"
	"droidpier/internal/profile"
	"golang.org/x/crypto/ssh"
)

// ErrRevoked means the web console no longer accepts this laptop's credential.
var ErrRevoked = errors.New("the web console revoked this laptop; run the install command again to relink")

var errServiceUnsupported = errors.New("background service unsupported")

// HTTPError is an error response from the web console.
type HTTPError struct {
	Status  int
	Message string
}

func (e *HTTPError) Error() string { return "web console: " + e.Message }

// OfflineError means the web console could not be reached.
type OfflineError struct{ Err error }

func (e *OfflineError) Error() string { return "reach the web console: " + e.Err.Error() }
func (e *OfflineError) Unwrap() error { return e.Err }

var errNotLinked = errors.New("this PC is not linked to a web console; run the install command from the console")

type state struct {
	URL        string `json:"url"`
	Credential string `json:"credential"`
	Laptop     string `json:"laptop"`
	User       string `json:"user"`
	ADB        string `json:"adb"`
}

type paths struct {
	dir, state, key, knownHosts string
}

func localPaths() (paths, error) {
	dir, err := profile.ConfigDir()
	if err != nil {
		return paths{}, err
	}
	return paths{
		dir:        dir,
		state:      filepath.Join(dir, "link.json"),
		key:        filepath.Join(dir, "id_ed25519"),
		knownHosts: filepath.Join(dir, "known_hosts"),
	}, nil
}

func loadState(p paths) (state, error) {
	data, err := os.ReadFile(p.state)
	if err != nil {
		if os.IsNotExist(err) {
			return state{}, errNotLinked
		}
		return state{}, err
	}
	var st state
	if err := json.Unmarshal(data, &st); err != nil || st.URL == "" || st.Credential == "" {
		return state{}, fmt.Errorf("invalid web console link in %s", p.state)
	}
	return st, nil
}

func writeFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".link-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(0600); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	return restrictFile(path)
}

// NormalizeURL accepts the console's base URL as shown in the install command.
func NormalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid web console URL %q: use http://HOST:PORT", raw)
	}
	return u.String(), nil
}

func call(ctx context.Context, method, base, path, credential string, body, result any) error {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, base+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return &OfflineError{err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized && credential != "" {
		return ErrRevoked
	}
	if resp.StatusCode/100 != 2 {
		var problem Error
		message := resp.Status
		if json.Unmarshal(data, &problem) == nil && problem.Error != "" {
			message = problem.Error
		}
		return &HTTPError{Status: resp.StatusCode, Message: message}
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(data, result)
}

// sshKey returns the public half of the laptop's dedicated forwarding key.
func sshKey(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		signer, err := ssh.ParsePrivateKey(data)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", path, err)
		}
		return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	host, _ := os.Hostname()
	block, err := ssh.MarshalPrivateKey(private, "droidpier@"+host)
	if err != nil {
		return "", err
	}
	if err := writeFile(path, pem.EncodeToMemory(block)); err != nil {
		return "", err
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	if err := writeFile(path+".pub", []byte(line+" droidpier@"+host+"\n")); err != nil {
		return "", err
	}
	return line, nil
}

func knownHosts(a Assignment) ([]byte, error) {
	host := a.SSH.Host
	if a.SSH.Port != 22 {
		host = "[" + host + "]:" + strconv.Itoa(a.SSH.Port)
	}
	var b strings.Builder
	for _, raw := range a.SSH.HostKeys {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(raw))
		if err != nil {
			return nil, fmt.Errorf("web console sent an invalid SSH host key: %w", err)
		}
		b.WriteString(host + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))) + "\n")
	}
	if b.Len() == 0 {
		return nil, errors.New("web console sent no SSH host key")
	}
	return []byte(b.String()), nil
}

func profilesFor(a Assignment, p paths) ([]profile.Profile, error) {
	if ip := net.ParseIP(a.SSH.Host); ip == nil || a.SSH.Port < 1 || a.SSH.Port > 65535 {
		return nil, fmt.Errorf("web console sent an invalid SSH endpoint")
	}
	var result []profile.Profile
	seen := make(map[string]bool)
	for _, d := range a.Devices {
		pr := profile.Profile{
			Name: d.Profile, SSH: a.SSH.User + "@" + a.SSH.Host, Kind: profile.Kind(d.Kind), Port: d.Port,
			SSHPort: a.SSH.Port, Identity: p.key, KnownHosts: p.knownHosts, Managed: true,
			Device: d.Name, ConsoleToken: d.ConsoleToken,
		}
		if pr.Kind == profile.Phone {
			pr.Phone = d.Host
		}
		if err := pr.Validate(); err != nil {
			return nil, fmt.Errorf("device %s: %w", d.Name, err)
		}
		if seen[pr.Name] {
			return nil, fmt.Errorf("web console sent duplicate profile %s", pr.Name)
		}
		seen[pr.Name] = true
		result = append(result, pr)
	}
	return result, nil
}

// apply writes the pinned host keys and web-managed profiles for an assignment.
func apply(a Assignment, p paths, store profile.Store) ([]profile.Profile, []string, error) {
	profiles, err := profilesFor(a, p)
	if err != nil {
		return nil, nil, err
	}
	hosts, err := knownHosts(a)
	if err != nil {
		return nil, nil, err
	}
	if current, err := os.ReadFile(p.knownHosts); err != nil || !bytes.Equal(current, hosts) {
		if err := writeFile(p.knownHosts, hosts); err != nil {
			return nil, nil, err
		}
	}
	replaced, err := store.SyncManaged(profiles)
	return profiles, replaced, err
}

type JoinOptions struct {
	ADBPath string
	Name    string
	Service bool
}

// Join links this PC to a web console with a one-time install token.
func Join(ctx context.Context, rawURL, token string, options JoinOptions, out io.Writer) error {
	base, err := NormalizeURL(rawURL)
	if err != nil {
		return err
	}
	p, err := localPaths()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		return err
	}
	store, err := profile.Open()
	if err != nil {
		return err
	}
	setup, cancel := context.WithTimeout(ctx, 30*time.Second)
	adbPath, adbKey, err := client.ADBPublicKey(setup, options.ADBPath)
	cancel()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "ADB: %s\n", adbPath)
	publicKey, err := sshKey(p.key)
	if err != nil {
		return fmt.Errorf("prepare the SSH forwarding key: %w", err)
	}
	name := options.Name
	if name == "" {
		name, _ = os.Hostname()
	}
	previous, previousErr := loadState(p)
	var joined JoinResponse
	request := JoinRequest{Token: strings.TrimSpace(token), Name: name, SSHKey: publicKey, ADBKey: string(adbKey)}
	if err := call(ctx, http.MethodPost, base, "/api/join", "", request, &joined); err != nil {
		return err
	}
	if previousErr == nil && previous.Credential != joined.Credential {
		if err := call(ctx, http.MethodPost, previous.URL, "/api/leave", previous.Credential, struct{}{}, nil); err != nil && !errors.Is(err, ErrRevoked) {
			fmt.Fprintf(out, "Warning: could not revoke the previous link at %s: %v\n", previous.URL, err)
		}
	}
	st := state{URL: base, Credential: joined.Credential, Laptop: joined.Laptop, User: joined.User, ADB: adbPath}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(p.state, append(data, '\n')); err != nil {
		return err
	}
	profiles, replaced, err := apply(joined.Assignment, p, store)
	if err != nil {
		return err
	}
	for _, name := range replaced {
		fmt.Fprintf(out, "Replaced the existing profile %s with the web-managed one.\n", name)
	}
	fmt.Fprintf(out, "Linked to %s as %s (SSH %s:%d).\n", base, joined.User, joined.SSH.Host, joined.SSH.Port)
	if len(profiles) == 0 {
		fmt.Fprintln(out, "No devices are assigned yet. They will connect automatically once assigned.")
	}
	for _, pr := range profiles {
		fmt.Fprintf(out, "Device: %s (%s)\n", pr.Name, pr.Kind)
	}
	if !options.Service {
		fmt.Fprintln(out, "Run `remote-android agent` to keep the assigned devices connected.")
		return nil
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.Abs(exe)
	}
	if err != nil {
		return err
	}
	where, err := installService(ctx, exe)
	if errors.Is(err, errServiceUnsupported) {
		fmt.Fprintf(out, "Background service unavailable (%v).\nRun `remote-android agent` in a terminal you keep open to keep devices connected.\n", err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("install the background agent: %w", err)
	}
	fmt.Fprintf(out, "Background agent installed: %s\nDevices appear in `adb devices -l` and Android Studio once connected.\n", where)
	return nil
}

// Leave stops the agent, removes web-managed profiles and local link files,
// and revokes the credential on the web console.
func Leave(ctx context.Context, out io.Writer) error {
	p, err := localPaths()
	if err != nil {
		return err
	}
	if err := uninstallService(ctx); err != nil && !errors.Is(err, errServiceUnsupported) {
		return fmt.Errorf("remove the background agent: %w", err)
	}
	if st, err := loadState(p); err == nil {
		if err := call(ctx, http.MethodPost, st.URL, "/api/leave", st.Credential, struct{}{}, nil); err != nil && !errors.Is(err, ErrRevoked) {
			fmt.Fprintf(out, "Warning: could not revoke this laptop on %s; revoke it in the web console: %v\n", st.URL, err)
		}
	}
	store, err := profile.Open()
	if err != nil {
		return err
	}
	if _, err := store.SyncManaged(nil); err != nil {
		return err
	}
	for _, path := range []string{p.state, p.knownHosts, p.key, p.key + ".pub"} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	fmt.Fprintln(out, "Unlinked this PC from the web console and removed its managed profiles.")
	return nil
}
