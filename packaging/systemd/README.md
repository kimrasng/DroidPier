# User service

`avd create` registers `droidpier-NAME.service` in the user's systemd unit
directory. The generated unit invokes the installed executable's fixed
`avd _exec NAME` entrypoint. Keep that executable at its original path.
The unit is not enabled automatically; `systemctl --user enable
droidpier-NAME.service` opts into startup at login. An administrator may need
to enable user lingering for operation after logout and at boot.

The isolated `$HOME/.android/adbkey.pub` bootstrap is a candidate based on
[Google's emulator container launcher](https://github.com/google/android-emulator-container-scripts/blob/master/emu/templates/launch-emulator.sh).
That example also disables authentication, which DroidPier does **not** do.
Public-key-only initialization, whether authentication is enforced by the
selected image, loopback bindings and persistence are **pending validation on
real Ubuntu/KVM and Emulator versions**; do not treat AVD access as secure or
supported until tested. No client private key is installed.
