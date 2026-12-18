package link

import (
	"strings"
	"unicode/utf16"
)

// Service definitions are generated here for every OS so that they can be
// tested on any platform; service_*.go register them with the local OS.

const (
	launchLabel = "com.droidpier.agent"
	agentUnit   = "droidpier-agent.service"
	agentTask   = "DroidPierAgent"
)

func xmlText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}

// launchdPlist describes a macOS LaunchAgent. Exit status 0 means the link
// was revoked or removed, so launchd only restarts other exits.
func launchdPlist(exe, log string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + launchLabel + `</string>
	<key>ProgramArguments</key>
	<array><string>` + xmlText(exe) + `</string><string>agent</string></array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
	<key>ThrottleInterval</key><integer>10</integer>
	<key>AbandonProcessGroup</key><true/>
	<key>ProcessType</key><string>Background</string>
	<key>StandardOutPath</key><string>` + xmlText(log) + `</string>
	<key>StandardErrorPath</key><string>` + xmlText(log) + `</string>
</dict>
</plist>
`
}

// systemdUnit describes a systemd user service. KillMode=process keeps the
// shared local ADB server running when the agent restarts.
func systemdUnit(exe string) string {
	quote := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`).Replace(exe) + `"`
	return "[Unit]\nDescription=DroidPier device agent\nAfter=network-online.target\n[Service]\nExecStart=" +
		quote + " agent\nRestart=on-failure\nRestartSec=10\nKillMode=process\n[Install]\nWantedBy=default.target\n"
}

// windowsArg quotes one argument for the Windows command line parser.
func windowsArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, r := range s {
		switch r {
		case '\\':
			slashes++
			continue
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes*2+1))
		default:
			b.WriteString(strings.Repeat(`\`, slashes))
		}
		slashes = 0
		b.WriteRune(r)
	}
	b.WriteString(strings.Repeat(`\`, slashes*2))
	b.WriteByte('"')
	return b.String()
}

// taskXML describes a per-user Scheduled Task started at logon. conhost
// --headless gives the agent and its ssh/adb children a console without a
// window, even when Windows Terminal is the default terminal.
func taskXML(exe, user, log string) string {
	args := "--headless " + windowsArg(exe) + " agent --log " + windowsArg(log)
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>DroidPier device agent</Description></RegistrationInfo>
  <Triggers>
    <LogonTrigger><Enabled>true</Enabled><UserId>` + xmlText(user) + `</UserId></LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + xmlText(user) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>true</Hidden>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <RestartOnFailure><Interval>PT1M</Interval><Count>999</Count></RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>conhost.exe</Command>
      <Arguments>` + xmlText(args) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// icaclsArgs grants full control to one SID and drops inherited entries.
// The SID form avoids ambiguity with localized or domain account names.
func icaclsArgs(path, sid string) []string {
	return []string{path, "/inheritance:r", "/grant:r", "*" + sid + ":F"}
}

// utf16File encodes text as UTF-16LE with a byte order mark, which schtasks
// expects for XML task definitions.
func utf16File(s string) []byte {
	units := utf16.Encode([]rune(strings.ReplaceAll(s, "\n", "\r\n")))
	b := make([]byte, 2, 2+2*len(units))
	b[0], b[1] = 0xff, 0xfe
	for _, u := range units {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}
