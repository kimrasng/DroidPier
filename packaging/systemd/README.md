# User services

## AVD

`avd create` registers `droidpier-NAME.service` in the user's systemd unit
directory. The generated unit invokes the installed executable's fixed
`avd _exec NAME` entrypoint. Keep that executable at its original path.
The unit is not enabled automatically; `systemctl --user enable
droidpier-NAME.service` opts into startup at login. An administrator may need
to enable user lingering for operation after logout and at boot.

`_exec` passes the isolated `$HOME/.android/adbkey.pub` to the guest with
`-append-userspace-opt androidboot.qemu.adb.pubkey=<key>`; the emulator only
forwards that property by itself when a private `adbkey` exists, and no client
private key is installed. The guest records the key on its first boot only,
so one AVD trusts one key; `avd rekey` wipes userdata and snapshots to change
it. Only user-build images (the default `google_apis_playstore`) enforce ADB
authentication; `google_apis` is a userdebug build with `ro.adb.secure=0`.

Quick boot stays enabled: on `systemctl --user stop` the emulator saves the
`default_boot` snapshot, which also keeps writes the guest has not flushed.
The unit sets `TimeoutStopSec=120` so systemd waits for the snapshot before
sending SIGKILL. `avd start NAME --cold` skips loading it once.

## Restricted SSH for laptop forwarding

`web sshd-setup` registers `droidpier-sshd.service`, an unprivileged OpenSSH
`sshd -D -f STATE/sshd/sshd_config` bound to a Tailscale address. It accepts
public keys only, opens no sessions (`MaxSessions 0`, `ForceCommand
/bin/false`, `PermitTTY no`), allows local forwarding only, and reads its
`authorized_keys` from the web console, which restricts every key with
`permitopen` to the owner's assigned devices and restarts the service when a
permission is withdrawn.

## Laptop agent

`join` installs `droidpier-agent.service` on Linux laptops with
`KillMode=process`, so restarting the agent does not stop the shared local ADB
server. macOS uses a LaunchAgent and Windows a per-user Scheduled Task.
