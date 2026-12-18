package link

import (
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf16"
)

func validXML(t *testing.T, document string) {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(strings.Replace(document, `encoding="UTF-16"`, `encoding="UTF-8"`, 1)))
	decoder.Strict = true
	for {
		_, err := decoder.Token()
		if err != nil {
			if err.Error() == "EOF" {
				return
			}
			t.Fatalf("invalid XML: %v\n%s", err, document)
		}
	}
}

func TestServiceDefinitions(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
		xml     bool
	}{
		{
			name:    "macOS LaunchAgent",
			content: launchdPlist("/Users/min/My Apps & Tools/remote-android", "/Users/min/Library/Logs/DroidPier/agent.log"),
			want: []string{
				"<string>/Users/min/My Apps &amp; Tools/remote-android</string><string>agent</string>",
				"<key>SuccessfulExit</key><false/>", "<key>AbandonProcessGroup</key><true/>", "<key>RunAtLoad</key><true/>",
			},
			xml: true,
		},
		{
			name:    "Linux systemd user service",
			content: systemdUnit(`/home/min/bin dir/remote-"android"%`),
			want:    []string{`ExecStart="/home/min/bin dir/remote-\"android\"%%" agent`, "Restart=on-failure", "KillMode=process", "WantedBy=default.target"},
		},
		{
			name:    "Windows Scheduled Task",
			content: taskXML(`C:\Users\Min Kim\AppData\Local\Programs\remote-android\remote-android.exe`, `DESKTOP-1\Min Kim`, `C:\Users\Min Kim\AppData\Roaming\remote-android\agent.log`),
			want: []string{
				"<UserId>DESKTOP-1\\Min Kim</UserId>", "<LogonType>InteractiveToken</LogonType>", "<RunLevel>LeastPrivilege</RunLevel>",
				"<Command>conhost.exe</Command>",
				`<Arguments>--headless &quot;C:\Users\Min Kim\AppData\Local\Programs\remote-android\remote-android.exe&quot; agent --log &quot;C:\Users\Min Kim\AppData\Roaming\remote-android\agent.log&quot;</Arguments>`,
				"<RestartOnFailure><Interval>PT1M</Interval><Count>999</Count></RestartOnFailure>", "<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>", "<Hidden>true</Hidden>",
			},
			xml: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, want := range test.want {
				if !strings.Contains(test.content, want) {
					t.Errorf("missing %q in:\n%s", want, test.content)
				}
			}
			if test.xml {
				validXML(t, test.content)
			}
		})
	}
}

func TestWindowsArgumentQuoting(t *testing.T) {
	for in, want := range map[string]string{
		`C:\remote-android.exe`:           `C:\remote-android.exe`,
		`C:\Program Files\remote-android`: `"C:\Program Files\remote-android"`,
		`C:\dir with space\`:              `"C:\dir with space\\"`,
		`say "hi"`:                        `"say \"hi\""`,
		``:                                `""`,
	} {
		if got := windowsArg(in); got != want {
			t.Errorf("windowsArg(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestTaskDefinitionEncoding(t *testing.T) {
	data := utf16File("<a>\n한</a>")
	if data[0] != 0xff || data[1] != 0xfe || len(data)%2 != 0 {
		t.Fatal("missing UTF-16LE byte order mark")
	}
	units := make([]uint16, 0, len(data)/2-1)
	for i := 2; i < len(data); i += 2 {
		units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
	}
	if got := string(utf16.Decode(units)); got != "<a>\r\n한</a>" {
		t.Fatalf("decoded %q", got)
	}
}

func TestICACLSGrantsOnlyCurrentUser(t *testing.T) {
	got := strings.Join(icaclsArgs(`C:\Users\Min Kim\AppData\Roaming\remote-android\id_ed25519`, "S-1-5-21-1-2-3-1001"), "|")
	want := `C:\Users\Min Kim\AppData\Roaming\remote-android\id_ed25519|/inheritance:r|/grant:r|*S-1-5-21-1-2-3-1001:F`
	if got != want {
		t.Fatalf("got %s", got)
	}
}
