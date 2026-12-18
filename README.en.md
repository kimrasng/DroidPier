# DroidPier

[한국어](README.md) | English

**Run Android emulators on your own server and take the load off your laptop.**

DroidPier connects Android Virtual Devices (AVDs) on a self-hosted home or hosted server to your development computer over SSH. The server takes on the emulator's CPU, GPU, and memory load, while Android Studio, your app source, and Gradle builds stay on your computer. You can also connect an Android phone using wireless debugging when the server can reach it.

> **In development:** AVDs on a real Ubuntu server, ADB key authentication on the Google Play image, and one-line onboarding of a macOS laptop have been verified on hardware. Linux and Windows laptops, Android Studio debugging, and physical devices are not yet validated. See the [validation status](docs/compatibility.md) (Korean).

## Who is it for?

- Developers whose laptops struggle to run Android Studio and an emulator together.
- People who want to use resources on a home server or a server they manage.
- Teams and individuals who want to connect remote devices from the CLI and manage them through a web console.

## How it works

```mermaid
flowchart LR
    PC["Development computer<br/>Android Studio · ADB · Gradle"] -->|"SSH tunnel"| Server["Your server<br/>remote-android"]
    Server --> AVD["Android emulator · AVD"]
    Server -->|"Private network"| Phone["Android phone<br/>wireless debugging"]
```

App builds run on the development computer; remote Gradle builds are not provided. For a physical device, the server must be able to reach the device's IP address and wireless debugging port.

## Quick start: one-line onboarding from the web console

When the [web console](docs/web.ko.md) (Korean) is served on the server's Tailscale address, users link a development computer with one command shown right after signing up with an invite (or in **My account**). No SSH configuration or server account is needed.

```sh
# macOS, Linux
curl -fsSL http://100.71.97.35:8080/install.sh | sh -s -- <token>
```

```powershell
# Windows PowerShell
& ([scriptblock]::Create((irm http://100.71.97.35:8080/install.ps1))) '<token>'
```

The command installs `remote-android`, registers Android Studio's ADB public key and a dedicated SSH key, and keeps the assigned devices connected in the background (macOS LaunchAgent, Linux systemd user service, Windows Task Scheduler). The laptop key can only forward to assigned devices, and unassigning revokes it immediately. Run `remote-android leave` to unlink. If Android Studio 2026.1 or newer is installed, the command also installs the [DroidPier plugin](docs/studio-plugin.ko.md#android-studio-플러그인) (Korean), which lists assigned devices in Device Manager as `dev35 · DroidPier` with start, stop, and connect actions.

## Quick start: an AVD on your server

Prepare `remote-android` on both the development computer and the server. If no package is available on the [releases page](https://github.com/kimrasng/DroidPier/releases), [build from source](docs/development.ko.md) (Korean). The development computer also needs OpenSSH and the SDK Platform-Tools used by Android Studio.

1. **Prepare the server:** Set up SSH, KVM, Java, and Android SDK command-line tools on Ubuntu 24.04 x86-64, then run the diagnostic. Check KVM availability with your provider if using a hosted server.

   ```sh
   remote-android host doctor
   ```

2. **Create and start the AVD:** Copy the `adbkey.pub` public key used by Android Studio from your development computer to the server. Keep the private key on your computer. Install the binary at a stable path accessible to systemd. The default Google Play image enforces ADB key authentication, and an AVD trusts the single key registered at its first boot.

   ```sh
   remote-android avd create dev35 --api 35 --adb-public-key ./adbkey.pub
   remote-android avd start dev35
   remote-android avd status dev35
   ```

3. **Connect from your development computer:** Without the web console, use your configured SSH host alias and the ADB port shown above. `5555` is an example.

   ```sh
   remote-android profile add dev35 --ssh home-server --avd-port 5555
   remote-android connect dev35
   ```

After connecting, select the displayed device in Android Studio to run or debug your app. Press `Ctrl+C` to close the connection on your computer; run `remote-android avd stop dev35` on the server to stop the AVD. Stopping saves a quick-boot snapshot, so data is kept and the next start is fast.

For SSH and SDK setup, physical device pairing, and troubleshooting, see the [quick start guide](docs/quickstart.ko.md) (Korean).

## Web console

Administrators can manage users and device assignments and create, start, stop, or re-key AVDs. Users join with a single-use **invite link**, choose their own password, and see the one-line laptop install command right after signing up. Password resets and the first administrator (`web init-admin`) also use links, and links can be emailed when SMTP is configured. See the [web console guide](docs/web.ko.md) (Korean).

SSH forwarding rights of laptops linked with an install command follow web assignments and are revoked immediately when a device is unassigned, an account is disabled, or the laptop is unlinked. Server SSH accounts created outside the console and the ADB key an AVD already trusts are not changed (re-keying wipes the AVD's data).

## Status and roadmap

- [x] Implement SSH connections, device profiles, and wireless debugging connections
- [x] Implement Linux AVD management and the web console
- [x] Implement one-line onboarding for macOS, Linux, and Windows laptops (verified on macOS)
- [x] Set up automated tests and CI and release workflows
- [ ] Validate AVD creation, persistence, and data retention on a real Ubuntu/KVM server (running and snapshot retention confirmed; evidence in progress)
- [x] Validate AVD public key authentication and rejection of unregistered keys (Google Play API 35 image)
- [ ] Validate Linux and Windows laptops on real hardware
- [ ] Validate physical device pairing and reconnection, and Android Studio run and debug workflows
- [ ] Publish compatibility and performance measurements from real environments

Checked items indicate implementation, not verified real-world support. See the [compatibility status](docs/compatibility.md) and [validation procedures](qa/README.md) (Korean).

## Documentation

The detailed guides are currently in Korean.

- [Quick start and troubleshooting](docs/quickstart.ko.md)
- [Web console](docs/web.ko.md)
- [Android Studio integration and CLI contract](docs/studio-plugin.ko.md)
- [Compatibility and validation status](docs/compatibility.md)
- [Development, builds, and releases](docs/development.ko.md)
- [Implementation plan](plan.md)

## License

[Apache License 2.0](LICENSE) · Copyright 2026 Dohyun Kim. See [NOTICE](NOTICE) for project attribution.
