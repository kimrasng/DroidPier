# 빠른 시작

현재 문서는 개발 중인 CLI의 사용 방법입니다. 확인된 환경과 남은 검증은 [호환성 문서](compatibility.md)를 참고하세요.

## 개발 PC 준비

1. 배포 압축 파일을 쓸 때는 먼저 함께 받은 `SHA256SUMS`와 파일의 해시를 비교합니다. macOS는 `shasum -a 256 <파일>`, Linux는 `sha256sum <파일>`, Windows PowerShell은 `Get-FileHash -Algorithm SHA256 <파일>`을 사용합니다.
2. 압축을 풀거나 [소스에서 빌드](development.ko.md#소스에서-빌드)합니다. 바이너리 위치를 `PATH`에 추가하거나 전체 경로로 실행합니다.
3. OpenSSH 클라이언트를 설치하고 `~/.ssh/config`에 서버를 등록합니다. 예를 들어 `Host home-server`에 `HostName`, `User`, 필요하면 `IdentityFile`을 지정합니다. 최초 접속은 `ssh home-server`로 서버 지문을 확인합니다. 암호가 걸린 SSH 키는 SSH 에이전트에 로드합니다. CLI 연결은 이미 설정된 SSH 인증을 사용합니다.
4. Android Studio에서 사용하는 SDK의 Platform-Tools를 설치합니다. 선택된 ADB 경로는 연결 시작 시 출력됩니다. 다르면 `remote-android connect <이름> --adb "<SDK의 adb 경로>"`로 지정합니다.

## 집 서버 또는 외부 서버의 AVD

1. Ubuntu 24.04 x86-64 서버에서 SSH, `/dev/kvm`, Java와 [Android SDK 명령줄 도구](https://developer.android.com/tools/sdkmanager)를 준비합니다. 외부 호스팅이라면 가상 머신에 KVM이 제공되는지 확인합니다. SDK가 기본 위치 `~/Android/Sdk`와 다르면 `ANDROID_HOME`을 지정합니다.
2. 서버에서 `remote-android host doctor`를 실행합니다. KVM 장치는 있지만 접근이 거부되면 서버 관리자에게 해당 계정의 권한을 요청한 뒤 다시 로그인합니다. 마지막 로그아웃 뒤에도 AVD를 유지하려면 서버에서 `loginctl enable-linger "$USER"`를 실행합니다. 서버 정책에 따라 관리자 권한이 필요할 수 있습니다.
3. 개발 PC에서 Android Studio의 ADB가 사용하는 **`adbkey.pub`**만 서버로 전달합니다. 키가 아직 없다면 같은 SDK의 `adb start-server`를 실행한 후 사용자 Android 설정 디렉터리에서 공개 키를 찾습니다. AVD 자동 초기화와 키 검증은 현재 실장비 검증 대상입니다.
4. 서버에서 다음을 실행합니다. 바이너리는 systemd가 계속 사용할 고정 경로에 설치해 두세요.

   ```sh
   remote-android avd create dev35 --api 35 --adb-public-key ./adbkey.pub
   remote-android avd start dev35
   remote-android avd status dev35
   ```

5. 출력된 **ADB port**로 개발 PC에서 등록합니다. 아래 `5555`는 예시입니다.

   ```sh
   remote-android profile add dev35 --ssh home-server --avd-port 5555
   remote-android connect dev35
   ```

6. Android Studio에서 표시된 시리얼을 선택하고 Run 또는 Debug를 실행합니다. `Ctrl+C`는 개발 PC의 연결을 종료합니다. AVD를 종료할 때는 서버에서 `remote-android avd stop dev35`를 실행합니다. `avd status`의 `Service: active`는 프로세스가 실행 중이라는 뜻입니다. Android 부팅 완료는 연결 후 `adb -s <시리얼> shell getprop sys.boot_completed`의 `1`로 확인할 수 있습니다.

## 실기기 무선 디버깅

Android 11 이상 폰에서 무선 디버깅을 켜고, **SSH 서버에서 폰의 IP와 포트에 접근할 수 있는지** 확인합니다. 외부 서버에서 집의 폰을 쓰려면 서버와 폰 사이에 VPN 등 사설 경로가 필요합니다.

```sh
remote-android profile add phone --ssh home-server --phone 192.168.1.40 --port 37171
remote-android connect phone --pair-port 45729
```

`--port`는 **무선 디버깅 기본 화면**의 연결 포트, `--pair-port`는 **페어링 코드 화면**의 포트입니다. 명령이 표시하는 숨김 입력 프롬프트에 코드를 넣습니다. 이후 같은 개발 PC에서 페어링이 유효하면 `remote-android connect phone`만 실행합니다.

포트만 바뀌면 `remote-android connect phone --port 38943`, IP도 바뀌면 `remote-android connect phone --phone 192.168.1.41 --port 38943`을 사용합니다. 연결이 성공해야 새 주소를 저장합니다.

## 문제 해결

- **Studio에 기기가 없음:** CLI가 출력한 시리얼이 같은 SDK의 `adb devices -l`에 있는지 확인합니다. 다른 SDK가 선택됐다면 `--adb`를 지정합니다.
- **SSH 터널은 열리지만 ADB 연결 실패:** AVD의 상태와 포트 또는 폰의 현재 IP와 연결 포트를 확인합니다. SSH 서버의 로컬 포워딩 허용 여부도 확인합니다.
- **폰 페어링 실패:** 새 코드와 그 화면의 포트로 재시도합니다. 페어링 성공 뒤 연결에 실패했다면 먼저 기본 화면의 연결 포트를 갱신합니다.
- **부팅 지연:** 서버에서 `journalctl --user -u droidpier-dev35.service`를 확인합니다. 로컬 웹 서비스를 앱에서 시험할 때는 연결된 시리얼로 `adb -s <시리얼> reverse tcp:8080 tcp:8080`을 실행하고 앱에서 `127.0.0.1:8080`으로 접근합니다.
