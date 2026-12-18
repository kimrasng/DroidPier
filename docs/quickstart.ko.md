# 빠른 시작

현재 문서는 개발 중인 CLI의 사용 방법입니다. 확인된 환경과 남은 검증은 [호환성 문서](compatibility.md)를 참고하세요.

## 웹 콘솔로 한 줄 연결 (권장)

서버 관리자가 [웹 콘솔을 Tailscale 주소로 열고 노트북 연결을 준비](web.ko.md#노트북-한-줄-연결)했다면, 개발 PC에는 Tailscale, Android Studio(SDK Platform-Tools)와 OpenSSH 클라이언트만 있으면 됩니다. SSH 설정, 서버 계정, 공개 키 복사, 프로필 등록은 필요하지 않습니다.

1. 관리자에게 받은 **초대 링크**를 열어 사용자 이름과 비밀번호를 정합니다. 가입하면 바로 **시작하기** 화면에 설치 명령이 표시됩니다. 이미 계정이 있다면 콘솔에 로그인해 **내 계정 → 노트북 연결 → 설치 명령 만들기**를 누릅니다. 비밀번호를 잊었다면 관리자에게 재설정 링크를 요청합니다.
2. 개발 PC의 OS 탭에서 명령을 복사해 실행합니다. 명령은 10분 동안 한 번만 쓸 수 있습니다.

   ```sh
   # macOS·Linux 터미널
   curl -fsSL http://100.71.97.35:8080/install.sh | sh -s -- <토큰>
   ```

   ```powershell
   # Windows PowerShell (관리자 권한 불필요)
   & ([scriptblock]::Create((irm http://100.71.97.35:8080/install.ps1))) '<토큰>'
   ```

3. 백그라운드 에이전트가 할당된 기기를 연결합니다. AVD는 `emulator-5584`처럼 **에뮬레이터로**, 실제 기기는 `127.0.0.1:<포트>`로 `adb devices -l`과 Android Studio의 기기 목록에 나타납니다. 나타나면 Run 또는 Debug를 실행합니다. Studio의 Running Devices 창에는 원격 AVD 화면이 나오지 않으니 화면은 `scrcpy -s emulator-5584`로 보거나, `remote-android device connect <이름> --as device`로 실제 기기처럼 연결해 Studio 미러링을 씁니다([자세히](studio-plugin.ko.md#원격-avd가-studio에-보이는-방식)). 연결이 끊기면 자동으로 다시 붙고, 관리자가 할당을 바꾸면 30초 안에 반영됩니다.

| 개발 PC | 설치 위치 | 에이전트 로그 |
| --- | --- | --- |
| macOS | `~/.local/bin/remote-android` | `~/Library/Logs/DroidPier/agent.log` |
| Linux | `~/.local/bin/remote-android` | `journalctl --user -u droidpier-agent.service` |
| Windows | `%LOCALAPPDATA%\Programs\remote-android\remote-android.exe` | `%APPDATA%\remote-android\agent.log` |

할당된 기기와 연결 상태는 `remote-android devices`, 할당된 AVD 시작·중지는 `remote-android device start|stop <이름>`으로 합니다. 프로필은 `remote-android profile list`로 확인합니다. 이 PC의 연결을 해제하려면 `remote-android leave`를 실행합니다. 실제 기기를 처음 페어링할 때는 폰의 페어링 코드 화면에 표시된 포트로 `remote-android pair phone-<이름> --pair-port <포트>`를 실행합니다.

**보안 범위:** 설치 명령으로 만든 SSH 키는 할당된 AVD의 ADB·콘솔 포트(또는 할당된 폰 주소)로의 포워딩만 할 수 있고, 서버 셸에는 접속할 수 없습니다. 실제 보호 경계는 이 제한과 AVD 포트가 서버의 루프백에만 열린다는 점입니다. ADB 키 인증은 Google Play 이미지에서만 강제됩니다([자세히](web.ko.md#1-avd--adb-키-1개-첫-부팅-시-고정)).

## 개발 PC 준비 (수동 연결)

웹 콘솔 없이 서버 SSH 계정으로 직접 연결할 때의 절차입니다.

1. 배포 압축 파일을 쓸 때는 먼저 함께 받은 `SHA256SUMS`와 파일의 해시를 비교합니다. macOS는 `shasum -a 256 <파일>`, Linux는 `sha256sum <파일>`, Windows PowerShell은 `Get-FileHash -Algorithm SHA256 <파일>`을 사용합니다.
2. 압축을 풀거나 [소스에서 빌드](development.ko.md#소스에서-빌드)합니다. 바이너리 위치를 `PATH`에 추가하거나 전체 경로로 실행합니다.
3. OpenSSH 클라이언트를 설치하고 `~/.ssh/config`에 서버를 등록합니다. 예를 들어 `Host home-server`에 `HostName`, `User`, 필요하면 `IdentityFile`을 지정합니다. 최초 접속은 `ssh home-server`로 서버 지문을 확인합니다. 암호가 걸린 SSH 키는 SSH 에이전트에 로드합니다. Windows에서는 Windows에 포함된 OpenSSH(`C:\Windows\System32\OpenSSH\ssh.exe`)를 우선 사용합니다.
4. Android Studio에서 사용하는 SDK의 Platform-Tools를 설치합니다. CLI는 `ANDROID_HOME`, `ANDROID_SDK_ROOT`, OS별 기본 위치(macOS `~/Library/Android/sdk`, Linux `~/Android/Sdk`, Windows `%LOCALAPPDATA%\Android\Sdk`), `PATH` 순으로 adb를 찾습니다. 다르면 `--adb "<SDK의 adb 경로>"`로 지정합니다.

## 집 서버 또는 외부 서버의 AVD

1. Ubuntu 24.04 x86-64 서버에서 `/dev/kvm`, Java와 [Android SDK 명령줄 도구](https://developer.android.com/tools/sdkmanager)를 준비합니다. 외부 호스팅이라면 가상 머신에 KVM이 제공되는지 확인합니다. SDK가 기본 위치 `~/Android/Sdk`와 다르면 `ANDROID_HOME`을 지정합니다. **디스크:** AVD 하나에 시스템 이미지와 사용자 데이터로 약 2.5 GB, 빠른 부팅 스냅샷으로 약 1.3 GB가 더 필요합니다.
2. 서버에서 `remote-android host doctor`를 실행합니다. KVM 장치는 있지만 접근이 거부되면 서버 관리자에게 해당 계정의 권한을 요청한 뒤 다시 로그인합니다. 마지막 로그아웃 뒤에도 AVD와 제한된 SSH 서버를 유지하려면 `loginctl enable-linger "$USER"`를 실행합니다. 서버 정책에 따라 관리자 권한이 필요할 수 있습니다.
3. 개발 PC에서 Android Studio의 ADB가 사용하는 **`adbkey.pub`**만 서버로 전달합니다(웹 콘솔 사용 시 노트북 연결이 자동으로 등록합니다). 키가 아직 없다면 같은 SDK의 `adb start-server`를 실행한 후 `~/.android/adbkey.pub`(Windows `%USERPROFILE%\.android\adbkey.pub`)을 찾습니다.
4. 서버에서 다음을 실행합니다. 바이너리는 systemd가 계속 사용할 고정 경로에 설치해 두세요.

   ```sh
   remote-android avd create dev35 --api 35 --adb-public-key ./adbkey.pub
   remote-android avd start dev35
   remote-android avd status dev35
   ```

   기본 이미지는 **Google Play**(`--image google_apis_playstore`, user 빌드)로, 등록한 공개 키로만 ADB에 접속할 수 있습니다. `--image google_apis`는 userdebug 빌드라 **ADB 키 인증을 강제하지 않으며**, `avd create`·`avd status`가 이를 경고합니다. AVD는 첫 부팅 때 등록된 키 하나만 신뢰합니다. 키를 바꾸려면 데이터를 지우는 `remote-android avd rekey dev35 --adb-public-key ./new.pub --wipe-data`를 사용합니다.

5. 출력된 **ADB port**로 개발 PC에서 등록합니다. 아래 `5555`는 예시입니다.

   ```sh
   remote-android profile add dev35 --ssh home-server --avd-port 5555
   remote-android connect dev35
   ```

6. Android Studio에서 표시된 시리얼을 선택하고 Run 또는 Debug를 실행합니다. `Ctrl+C`는 개발 PC의 연결을 종료합니다. AVD를 종료할 때는 서버에서 `remote-android avd stop dev35`를 실행합니다. 종료할 때 에뮬레이터가 빠른 부팅 스냅샷을 저장하므로(수 초) 저장되지 않은 쓰기와 설정도 유지되고, 다음 시작은 몇 초 안에 끝납니다. `avd status`의 `Service: active`는 프로세스가 실행 중이라는 뜻입니다. Android 부팅 완료는 연결 후 `adb -s <시리얼> shell getprop sys.boot_completed`의 `1`로 확인할 수 있습니다.

## 실기기 무선 디버깅

Android 11 이상 폰에서 무선 디버깅을 켜고, **SSH 서버에서 폰의 IP와 포트에 접근할 수 있는지** 확인합니다. 외부 서버에서 집의 폰을 쓰려면 서버와 폰 사이에 VPN 등 사설 경로가 필요합니다.

```sh
remote-android profile add phone --ssh home-server --phone 192.168.1.40 --port 37171
remote-android connect phone --pair-port 45729
```

`--port`는 **무선 디버깅 기본 화면**의 연결 포트, `--pair-port`는 **페어링 코드 화면**의 포트입니다. 명령이 표시하는 숨김 입력 프롬프트에 코드를 넣습니다. 이후 같은 개발 PC에서 페어링이 유효하면 `remote-android connect phone`만 실행합니다. 연결 없이 페어링만 하려면 `remote-android pair phone --pair-port 45729`를 사용합니다.

포트만 바뀌면 `remote-android connect phone --port 38943`, IP도 바뀌면 `remote-android connect phone --phone 192.168.1.41 --port 38943`을 사용합니다. 연결이 성공해야 새 주소를 저장합니다.

## 문제 해결

- **Studio에 기기가 없음:** CLI·에이전트가 출력한 시리얼이 같은 SDK의 `adb devices -l`에 있는지 확인합니다. 다른 SDK가 선택됐다면 `--adb`를 지정합니다. 웹으로 연결한 PC는 위 표의 에이전트 로그를 확인합니다.
- **`unauthorized`:** Google Play 이미지 AVD가 다른 ADB 키로 처음 부팅된 경우입니다. 다른 사용자에게 재할당했거나 새 노트북을 연결해 키가 바뀌었다면 관리자가 웹의 **키 교체** 또는 `avd rekey`로 초기화해야 합니다.
- **SSH 터널은 열리지만 ADB 연결 실패:** AVD의 상태와 포트 또는 폰의 현재 IP와 연결 포트를 확인합니다. 에이전트 로그의 `administratively prohibited`는 해당 기기가 할당되지 않았다는 뜻입니다.
- **`Permission denied (publickey)`(웹 연결):** 노트북 연결이 해제됐거나 할당된 기기가 없습니다. 콘솔에서 확인한 뒤 필요하면 새 설치 명령을 실행합니다.
- **Windows에서 `OpenSSH client not found`:** 관리자 PowerShell에서 `Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0`을 실행합니다.
- **Linux에서 백그라운드 에이전트가 없음:** systemd 사용자 세션이 없는 환경(WSL 등)에서는 `join`이 서비스를 등록하지 않습니다. 열어 둔 터미널에서 `remote-android agent`를 실행합니다.
- **폰 페어링 실패:** 새 코드와 그 화면의 포트로 재시도합니다. 페어링 성공 뒤 연결에 실패했다면 먼저 기본 화면의 연결 포트를 갱신합니다.
- **부팅 지연이나 이상한 상태:** 서버에서 `journalctl --user -u droidpier-dev35.service`를 확인합니다. 스냅샷이 손상된 것 같다면 `remote-android avd stop dev35` 후 `remote-android avd start dev35 --cold`로 이번 한 번만 스냅샷 없이 부팅합니다. 앱이 개발 PC의 서버를 써야 하면 `adb -s <시리얼> reverse tcp:8080 tcp:8080`을 실행하고 앱에서 `127.0.0.1:8080`으로 접근합니다.
