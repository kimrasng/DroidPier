# DroidPier

[한국어](README.md) | English

**Run Android emulators on your own server and take the load off your laptop.**

DroidPier connects Android Virtual Devices (AVDs) on a self-hosted home or hosted server to your development computer over SSH. The server takes on the emulator's CPU, GPU, and memory load, while Android Studio, your app source, and Gradle builds stay on your computer. You can also connect an Android phone using wireless debugging when the server can reach it.

> **In development:** Real Ubuntu/KVM servers, AVD key authentication, Android Studio, and physical devices have not yet been validated. The commands below describe the implemented workflow; no environment has been confirmed as supported yet. See the [validation status](docs/compatibility.md) (Korean).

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

## Quick start: an AVD on your server

Prepare `remote-android` on both the development computer and the server. If no package is available on the [releases page](https://github.com/kimrasng/DroidPier/releases), [build from source](docs/development.ko.md) (Korean). The development computer also needs OpenSSH and the SDK Platform-Tools used by Android Studio.

1. **Prepare the server:** Set up SSH, KVM, Java, and Android SDK command-line tools on Ubuntu 24.04 x86-64, then run the diagnostic. Check KVM availability with your provider if using a hosted server.

   ```sh
   remote-android host doctor
   ```

2. **Create and start the AVD:** Copy the `adbkey.pub` public key used by Android Studio from your development computer to the server. Keep the private key on your computer. Install the binary at a stable path accessible to systemd.

   ```sh
   remote-android avd create dev35 --api 35 --adb-public-key ./adbkey.pub
   remote-android avd start dev35
   remote-android avd status dev35
   ```

3. **Connect from your development computer:** Use your configured SSH host alias and the ADB port shown above. `5555` is an example.

   ```sh
   remote-android profile add dev35 --ssh home-server --avd-port 5555
   remote-android connect dev35
   ```

After connecting, select the displayed device in Android Studio to run or debug your app. Press `Ctrl+C` to close the connection on your computer; run `remote-android avd stop dev35` on the server to stop the AVD. This end-to-end workflow has not yet been validated in a real environment.

For SSH and SDK setup, physical device pairing, and troubleshooting, see the [quick start guide](docs/quickstart.ko.md) (Korean).

## Web console

Administrators can manage users and device assignments and create, start, or stop AVDs. Users can see their assigned devices and connection commands. See the [web console guide](docs/web.ko.md) (Korean).

Web assignments control which devices appear in the dashboard. Removing an assignment or disabling an account does not revoke existing SSH access or ADB authorization.

## Status and roadmap

- [x] Implement SSH connections, device profiles, and wireless debugging connections
- [x] Implement Linux AVD management and the web console
- [x] Set up automated tests and CI and release workflows
- [ ] Validate AVD creation, persistence, and data retention on a real Ubuntu/KVM server
- [ ] Validate AVD public key authentication and rejection of unregistered keys
- [ ] Validate physical device pairing and reconnection, and Android Studio run and debug workflows
- [ ] Publish compatibility and performance measurements from real environments

Checked items indicate implementation, not verified real-world support. See the [compatibility status](docs/compatibility.md) and [validation procedures](qa/README.md) (Korean).

## Documentation

The detailed guides are currently in Korean.

- [Quick start and troubleshooting](docs/quickstart.ko.md)
- [Web console](docs/web.ko.md)
- [Compatibility and validation status](docs/compatibility.md)
- [Development, builds, and releases](docs/development.ko.md)
- [Implementation plan](plan.md)

## License

[Apache License 2.0](LICENSE) · Copyright 2026 Dohyun Kim. See [NOTICE](NOTICE) for project attribution.
