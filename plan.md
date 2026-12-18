# 자체 호스팅 원격 Android 개발 도구 구현 계획

## 1. 목표

성능이 낮은 노트북에서도 기존 Android Studio 프로젝트로 개발할 수 있게 한다. Android 가상 기기(AVD)는 사용자가 관리하는 집 서버나 호스팅 서버에서 실행한다. 실기기를 쓸 때는 서버가 그 기기에 연결할 수 있는 네트워크에 둔다. 개발 PC는 평소처럼 Android Studio를 열고, 원격 기기를 실행 대상으로 골라 앱을 설치하고 실행한다. 중단점, Logcat, 화면 확인까지 실제로 검증한 조합을 지원 대상으로 문서화한다.

AVD를 옮기면 에뮬레이션에 드는 CPU, GPU, 메모리 사용량을 서버가 부담한다. 앱 소스, Android Studio, SDK 및 Gradle 빌드는 개발 PC에 둔다. AVD가 느리거나 메모리를 많이 쓰는 사용자에게 먼저 가치를 제공한다. IDE나 빌드가 병목인 사용자를 위한 원격 빌드는 별도 기능으로 다룬다.

### 사용자가 겪게 될 흐름

1. 서버에 도구를 설치하고 `host doctor`를 실행한다. 서버가 AVD를 돌릴 수 있는지, 어떤 설정을 고쳐야 하는지 확인한다.
2. 서버에 `dev35` 같은 AVD를 만들거나, 서버에서 닿는 안드로이드 폰에 무선 디버깅을 켠다.
3. 개발 PC에서 원격 기기 프로필을 한 번 등록한다. 이후에는 `remote-android connect dev35`처럼 이름으로 연결한다. 웹 콘솔을 쓰는 팀은 **내 계정**에서 복사한 설치 명령 한 줄(macOS·Linux `curl … | sh`, Windows PowerShell)로 설치, 키 등록, 프로필 작성과 백그라운드 연결을 한 번에 끝낸다.
4. Android Studio의 기기 목록에서 원격 기기를 선택하고 **Run** 또는 **Debug**를 누른다. 연결을 끊고 다시 붙어도 서버의 AVD와 그 안의 앱 데이터는 남는다.

## 2. 첫 배포의 지원 범위

| 항목 | 지원 기준 |
| --- | --- |
| 서버 | Ubuntu 24.04 LTS, x86-64, OpenSSH 서버. AVD를 쓰는 경우 일반 사용자에게 `/dev/kvm` 접근 권한 필요 |
| 개발 PC | Windows 10·11, macOS, Ubuntu 24.04 (x86-64·ARM64). 각 OS의 네이티브 OpenSSH와 Android Studio가 사용하는 SDK Platform-Tools 사용 |
| 가상 기기 | Google Android Emulator의 Google APIs x86-64 이미지. 기본 API 35. 같은 서버에서 여러 AVD를 띄울 수 있게 하되, 동시 실행 수는 호스트 자원에 따라 결정 |
| 실기기 | Android 11 이상을 대상으로 무선 디버깅 연결. 최초 페어링과 포트 변경 후 재연결까지 지원. 배포 시 테스트한 Android 버전과 모델 공개 |
| 네트워크 | LAN, 기존 VPN, SSH로 접근 가능한 외부 서버. 실기기의 경우 SSH 서버에서 폰의 무선 디버깅 주소에 접근할 수 있어야 함 |
| 도구 인터페이스 | 동일한 CLI를 서버와 개발 PC에서 사용. 첫 연결은 단계별 안내, 이후에는 저장한 프로필로 실행 |
| 사용 형태 | 서버를 직접 관리하는 개인 또는 소규모 팀. AVD별 전용 개발 세션을 기본으로 하고 동시 접속을 보장하는 공유 디버깅은 범위 밖 |

USB로만 연결된 실기기, ARM 서버에서의 AVD 실행, 공개 기기 대여, 웹 관리 화면, 원격 Gradle 빌드는 후속 검토 항목이다. 그중 **USB 전용 실기기**는 USB 케이블만 연결하면 자동으로 뜨는 사용 흐름이 필요한지 확인한 뒤 확장한다. 첫 배포는 Android가 기본 제공하는 무선 디버깅으로 실기기를 지원한다. [공식 무선 디버깅 안내](https://developer.android.com/studio/run/device)

## 3. 아키텍처

```text
개발 PC                                              사용자 서버 / 사설망

Android Studio                                      Android Emulator (AVD)
   │                                                127.0.0.1:5555
로컬 SDK의 ADB                                         ▲
   │                                                   │
127.0.0.1:<로컬 포트> ────── SSH 로컬 포워딩 ────── sshd
                                                       │
                                                       ▼
                                             실기기 IP:<무선 디버깅 포트>
```

**기기 한 대의 연결만 로컬 ADB에 추가한다.** 클라이언트는 OpenSSH의 로컬 포워딩으로 로컬 루프백 포트와 원격 기기의 ADB 포트를 연결하고, 로컬 SDK의 `adb connect`를 호출한다. 기기의 설치, 셸, Logcat, 디버거 통신은 같은 로컬 ADB 서버를 사용한다. 이미 USB로 연결된 기기와 로컬 에뮬레이터도 같은 목록에 남는다. 서버 쪽 AVD는 콘솔 포트 `5554`와 ADB 포트 `5555`처럼 인접한 포트 쌍을 사용한다. [ADB 구조](https://developer.android.com/tools/adb) · [에뮬레이터 포트 규칙](https://developer.android.com/studio/run/emulator-commandline)

**서버에서 AVD 수명과 접속 수명을 별도로 관리한다.** AVD는 서버의 `systemd --user` 서비스로 실행한다. 연결이 끊기거나 개발 PC를 꺼도 AVD 프로세스는 계속 실행된다. AVD별 데이터 디렉터리를 두고 중지, 재시작 후에도 앱과 설정을 유지한다. 호스트 재부팅 후 자동 시작은 사용자가 해당 서비스에 설정한다. [Android Emulator 명령줄 실행](https://developer.android.com/studio/run/emulator-commandline)

**실기기 페어링은 개발 PC에서 한다.** 페어링 화면의 포트와 무선 디버깅 기본 화면의 연결 포트는 별개다. 최초 연결에서만 두 포트를 전달하고 `adb pair` 후 `adb connect`를 호출한다. 프로필에는 IP와 연결 포트만 저장한다. 기기 재부팅이나 Wi‑Fi 변경으로 연결 포트가 바뀌면 새 포트를 받는다. 기존 페어링이 유효하면 같은 PC에서 코드를 다시 입력할 필요가 없다. [ADB 무선 디버깅 안내](https://developer.android.com/tools/adb#wireless)

### 권한과 데이터

- 개발 PC에서 열린 포워딩 포트와 서버의 AVD 포트는 `127.0.0.1`에 바인딩한다. 외부에서 서버에 들어오는 경로는 사용자 SSH 설정 또는 기존 VPN을 사용한다.
- OpenSSH의 키 및 호스트 검증을 따르고, 연결 오류를 해결하기 위해 검증을 끄는 설정을 제공하지 않는다. 호스팅 서버에서 집의 실기기를 쓰려면 서버와 폰 사이에 별도 사설 경로가 있어야 한다.
- 첫 AVD 부팅 전에 해당 개발 PC의 **ADB 공개 키**를 AVD 전용 설정에 등록하고, 에뮬레이터에 `-append-userspace-opt androidboot.qemu.adb.pubkey=<키>`로 넘긴다(에뮬레이터는 개인 키가 있을 때만 이 값을 스스로 넘기며, 개인 키는 서버에 두지 않는다). 게스트는 첫 부팅에만 키 하나를 기록하므로 **AVD 하나에 키 하나**이고, 키 교체는 데이터 초기화(`avd rekey`)로만 한다. 기본 이미지는 키 인증을 강제하는 Google Play(user 빌드)이며, Google APIs 이미지(userdebug, `ro.adb.secure=0`)는 키를 강제하지 않음을 경고한다. [Google Emulator 컨테이너 예제의 키 처리](https://github.com/google/android-emulator-container-scripts/blob/master/emu/templates/launch-emulator.sh#L683-L724)
- 웹 콘솔은 루프백과 Tailscale 주소에서만 평문 HTTP로 열린다. 노트북 키는 콘솔 계정으로 권한 없이 실행하는 별도 sshd(`droidpier-sshd.service`)에 `restrict,port-forwarding,permitopen=…`으로 등록해 할당된 기기로의 포워딩만 허용하고, 권한이 줄면 sshd를 재시작해 기존 연결을 끊는다. 설치 토큰(1회용, 10분)과 노트북 인증 정보는 해시로 저장하고 콘솔에서 철회할 수 있다.
- 웹 콘솔 계정은 관리자가 비밀번호를 정해 전달하지 않는다. 첫 관리자(`web init-admin`), 사용자 초대, 비밀번호 재설정은 모두 1회용 링크(해시 저장, 만료, 철회 가능)로 하고, 초대받은 사람이 직접 사용자 이름과 비밀번호를 정한 뒤 바로 노트북 연결 안내를 받는다. 선택적인 SMTP(STARTTLS 또는 TLS 필수)로 링크를 메일로 보낸다.
- AVD는 빠른 부팅을 유지한다. `-no-snapshot`으로 SIGTERM을 받으면 게스트가 쓰지 않은 데이터를 잃기 때문에, 종료 시 `default_boot` 스냅샷을 저장하도록 하고 서비스에 `TimeoutStopSec=120`을 둔다. 손상 시에는 `avd start NAME --cold`로 한 번만 스냅샷 없이 부팅한다.
- 사용자별 프로필과 실행 로그는 사용자의 설정 디렉터리에 저장한다. 페어링 코드와 키 내용은 로그에 남기지 않는다. 설정을 갱신할 때는 임시 파일을 같은 디렉터리에 쓴 후 교체한다.
- 앱이 개발 PC의 서버에 접근해야 할 때는 `adb -s <기기> reverse`를 사용한다. 예를 들어 로컬 API가 `8080`에서 실행될 때 `adb -s <기기> reverse tcp:8080 tcp:8080`을 실행하고 앱은 `127.0.0.1:8080`을 사용한다. 실제 AVD에서 왕복 응답을 검증한다. [ADB 명령 참고](https://developer.android.com/tools/adb)

## 4. 명령과 설정

| 실행 위치 | 명령 | 관찰할 결과 |
| --- | --- | --- |
| 서버 | `remote-android host doctor` | OS, CPU, `/dev/kvm` 접근, SDK 도구 경로, SSH 상태와 실패 시 해결 방법 표시 |
| 서버 | `remote-android avd create dev35 --api 35 --adb-public-key ./adbkey.pub` | 이미지 설치에 필요한 패키지 표시 및 설치, 전용 AVD와 서비스 등록 |
| 서버 | `remote-android avd start dev35` | 서비스 시작. 반복 호출 시 같은 AVD의 상태 표시 |
| 서버 | `remote-android avd status dev35` | 서비스 상태, 기기 부팅 상태, ADB 포트와 로그 확인 방법 표시 |
| 서버 | `remote-android avd stop dev35` | 대상 서비스만 정상 종료. 데이터 디렉터리는 유지 |
| 서버 | `remote-android avd start dev35 --cold` | 이번 한 번만 빠른 부팅 스냅샷 없이 시작 |
| 서버 | `remote-android avd rekey dev35 --adb-public-key ./new.pub --wipe-data` | 사용자 데이터·스냅샷을 지우고 새 ADB 키로 첫 부팅 |
| 서버 | `remote-android web sshd-setup --listen <Tailscale IP>:2222` | 노트북 포워딩 전용 sshd를 사용자 서비스로 등록 |
| 개발 PC | `curl -fsSL http://<콘솔>/install.sh \| sh -s -- <토큰>` 또는 PowerShell `install.ps1` | 설치, `join`, 키 등록, 웹 관리 프로필과 백그라운드 에이전트 등록 |
| 개발 PC | `remote-android leave` | 에이전트·프로필·인증 정보를 지우고 콘솔에서 철회 |
| 개발 PC | `remote-android profile add dev35 --ssh dev@home-server --avd-port 5555` | 서버 주소와 AVD 포트 저장 |
| 개발 PC | `remote-android profile add phone --ssh dev@home-server --phone 192.168.1.40 --port 37171` | 서버가 접근할 실기기 IP와 현재 연결 포트 저장 |
| 개발 PC | `remote-android connect phone --pair-port 45729` | 대화형으로 코드를 받아 페어링한 후 기기를 실행 대상으로 추가 |
| 개발 PC | `remote-android connect dev35` | 초기 연결과 ADB 상태를 확인하고 기기 이름 및 시리얼 표시. `Ctrl+C`로 연결 종료 |
| 개발 PC | `remote-android connect phone --port 38943` | 변경된 포트로 연결. 성공한 경우에만 새 포트를 프로필에 저장 |

SSH 대상에는 `~/.ssh/config`의 호스트 별칭을 쓸 수 있게 한다. 클라이언트는 `--adb`로 지정된 실행 파일을 우선하고, `ANDROID_HOME`, OS별 기본 SDK 위치, `PATH` 순으로 탐색한다. ADB 경로가 Android Studio의 SDK와 다를 때는 경로를 명시하는 방법을 안내한다. 여러 프로필을 연결하면 각각 로컬 포트를 할당하며, 종료 시 각 프로필이 소유한 시리얼만 분리한다.

## 5. 구현 산출물

아래는 구현 단계에서 사용할 저장소 구조다. 구현 언어는 **Go**를 기본으로 한다. SDK와 OpenSSH가 설치된 PC에서 별도 런타임 설치 없이 실행 파일 하나를 내려받아 사용할 수 있고, 같은 코드로 Windows, macOS, Linux 클라이언트를 빌드할 수 있다. 서버와 클라이언트는 운영체제별 실행 경계를 나눈다.

| 경로 | 책임 |
| --- | --- |
| `cmd/remote-android/` | 명령 등록, 도움말, 오류 출력과 종료 코드 |
| `internal/host/` | 호스트 진단, SDK 도구 탐색, AVD 상태와 systemd 서비스 관리 |
| `internal/client/` | OpenSSH 프로세스, ADB 페어링·연결·정리, 프로필 명령 |
| `internal/profile/` | 이름과 포트 검증, 설정 파일 읽기, 원자적 갱신 |
| `packaging/systemd/` | 사용자 서비스 템플릿 및 고정된 실행 진입점 |
| `docs/quickstart.ko.md` | 집 서버와 외부 서버의 설치 순서, AVD 및 실기기 연결, 문제 해결 |
| `docs/compatibility.md` | 실제 검증한 호스트, 개발 PC, Android Studio, Platform-Tools, 기기 및 이미지 버전 |
| `qa/` | 실제 Emulator·실기기 검증 절차와 증거 수집 양식 |

배포 형태는 OS별 압축 파일과 체크섬을 기본으로 한다. Linux 서버 패키지는 사용자 권한으로 설치할 수 있도록 하고, KVM 권한 부여나 SSH 서비스 설정처럼 관리자 권한이 필요한 변경은 사용자가 수행할 명령을 명시한다. SDK 도구와 시스템 이미지 설치에는 Google의 공식 패키지 경로를 사용한다. SDK 라이선스 동의가 필요하면 공식 절차로 안내한다. [SDK Manager](https://developer.android.com/tools/sdkmanager) · [Linux KVM 가속](https://developer.android.com/studio/run/emulator-acceleration)

## 6. 구현 순서

### 의존 관계

1번에서 실제 연결 방향을 확인한 뒤 2번과 3번을 각각 진행한다. 4번은 3번을 사용한다. 5번은 2~4번의 명령과 동작을 기준으로 작성하고, 마지막에 설치부터 디버깅까지 전체를 검증한다.

## Todos

- [ ] 1. 실제 AVD와 실기기의 연결 계약 검증

  - Recommended task executor category: unspecified-high
  - 개발 PC와 분리된 Ubuntu x86-64 KVM 서버에서 API 35 AVD를 헤드리스로 시작한다. AVD 데이터 생성 전에 개발 PC의 ADB 공개 키를 등록한다. 원격 호스트에 뜬 포트 쌍이 루프백으로 제한되는지 확인한다.
  - 수동 기준 명령은 `ssh -N -L 127.0.0.1:15555:127.0.0.1:5555 dev@server`와 `adb connect 127.0.0.1:15555`다. `adb -s 127.0.0.1:15555 get-state`가 `device`를 반환해야 한다. 원격 호스트 포트, 로컬 포트, Android Studio 버전을 기록한다.
  - 실기기에서 페어링 포트와 연결 포트를 각각 터널링한다. 페어링 성공 후 연결 포트만으로 다시 붙고, 무선 디버깅을 껐다 켠 후 새 포트로 다시 붙는지 확인한다.
  - 두 기기에서 동일한 디버그 APK로 **Run**, 브레이크포인트 정지, Logcat을 재현한다. 화면은 Android Studio의 Running Devices를 우선 확인하고, 호환성 문제가 있는 조합은 같은 ADB 연결을 쓰는 `scrcpy`를 검증한 뒤 호환성 문서에 명시한다.
  - 실패 검증은 새 ADB 키에서 승인이 필요함을 확인하고, 연결 포트 대신 페어링 포트를 지정했을 때 오류가 재현되는지 보는 것이다. 이미지가 공개 키로 초기화되지 않으면 Emulator 버전과 원인을 좁혀 지원 조합을 정한다. 인증이 유지된 동작 증거가 확보되기 전에는 AVD 지원을 완료로 표시하지 않는다.
  - 증거는 `qa/evidence/01-transport.md`에 명령, 소프트웨어 버전, 결과와 함께 남긴다.

- [ ] 2. Linux 호스트의 AVD 생성과 수명 관리 구현

  - Recommended task executor category: unspecified-high
  - `internal/host/`에 진단, SDK 패키지 확인, 프로필별 데이터 저장, 포트 쌍 할당, 서비스 등록을 구현한다. AVD별 상태를 분리하고 동시 생성 시 포트 할당을 잠근다. 중간 실패 시 현재 작업이 만든 미완료 등록만 정리한다.
  - 같은 이름으로 `avd create`가 다시 실행되면 기존 AVD를 덮어쓰지 않는다. 포트 충돌 시 이유와 다음 동작을 출력한다. 서비스 시작과 부팅 완료를 별도 상태로 표시하고, 시작과 중지 명령은 반복 실행할 수 있게 한다.
  - `host doctor`에서 KVM 가속과 현재 사용자의 접근 권한을 검증한다. `avd start` 후 접속용 SSH 세션에서 로그아웃해도 AVD가 살아 있는지 확인한다. 앱 설정값을 하나 기록하고 AVD 중지와 재시작을 거쳐 값이 남는지 확인한다.
  - 실패 검증은 KVM 접근이 없는 계정, 이미 사용 중인 포트, 설치되지 않은 SDK에서 각각 진단이 원인을 표시하는지 확인하는 것이다. 증거는 `qa/evidence/02-host.md`에 남긴다.

- [ ] 3. 개발 PC의 SSH 터널과 로컬 ADB 연결 구현

  - Recommended task executor category: unspecified-high
  - `internal/client/`가 OpenSSH 프로세스를 백그라운드로 관리하되 연결 명령은 전경에서 유지한다. 포워딩 설정에 실패하면 `adb connect`를 호출하기 전에 오류를 낸다. 성공 메시지는 대상 시리얼의 ADB 상태가 `device`가 된 뒤 출력한다.
  - 임시 포트의 바인딩 충돌은 새 포트로 제한 횟수만큼 재시도한다. SSH 종료, 인증 실패, `offline`, `unauthorized`, 연결 타임아웃에 각각 다른 진단을 표시한다. 폰 IP나 포트 값은 셸 명령 문자열에 조합하지 않고 검증한 뒤 실행 파일의 인자로 전달한다.
  - 종료할 때 해당 시리얼만 `adb disconnect`하고 SSH 프로세스를 정리한다. 로컬 ADB 서버 자체는 기존 방식대로 유지한다. 연결을 두 개 연 상태에서 하나를 끊고 다른 원격 기기와 기존 로컬 기기가 계속 응답하는지 검증한다.
  - 실패 검증은 SSH 호스트 키 불일치, ADB 포트가 닫힌 서버, 연결 도중 SSH 종료다. 각각 제한 시간 안에 프로세스가 정리되고 사용자가 조치할 수 있는 오류를 확인한다. 증거는 `qa/evidence/03-client.md`에 남긴다.

- [ ] 4. 실기기 페어링과 프로필 재연결 구현

  - Recommended task executor category: unspecified-high
  - `internal/profile/`에 저장한 SSH 대상, 기기 종류, 포트, 폰 IP의 읽기와 갱신을 구현한다. 프로필에서 각 기기 종류에 필요한 필드를 검증한다. 페어링 코드는 터미널에서 숨김 입력으로 읽어 하위 프로세스 표준 입력에 전달한다.
  - 페어링 코드를 새로 발급받는 경우와 기존 페어링을 재사용하는 경우를 실제 폰에서 각각 확인한다. 페어링 종료 후 열어 둔 임시 연결을 닫고, 성공한 기본 연결만 활성 상태로 둔다.
  - 실패 검증은 만료된 코드, 잘못된 연결 포트, 서버에서 닿지 않는 폰 IP다. 오류 후 재시도할 수 있고 기존 연결 프로필이 잘못된 포트로 바뀌지 않아야 한다. 증거는 `qa/evidence/04-phone.md`에 남긴다.

- [ ] 5. 설치 안내와 배포 패키지 준비

  - Recommended task executor category: unspecified-high
  - macOS ARM64와 x86-64, Windows x86-64, Ubuntu x86-64용 패키지를 빌드한다. 호스트 명령의 검증된 지원 대상과 개발 PC 지원 대상을 도움말과 설치 문서에 표시한다.
  - 한국어 빠른 시작에 **집 서버 AVD**, **KVM이 제공되는 외부 서버 AVD**, **같은 사설망의 실기기** 절차를 넣는다. 로컬 SDK가 설치됐지만 PATH에 없을 때, KVM이 없을 때, Android Studio에서 원격 기기가 안 보일 때의 진단도 포함한다.
  - 깨끗한 환경에서 안내대로 설치하고 연결한다. Windows는 WSL 없이 PowerShell에서 실행하고, macOS와 Ubuntu에서도 공백이 있는 파일 경로와 SSH 별칭을 확인한다. 체험 사용자가 별도 IDE 플러그인 없이 샘플 앱을 한 번 실행할 수 있어야 한다.
  - 실패 검증은 배포 파일 체크섬 불일치와 필수 도구 누락이다. 증거는 `qa/evidence/05-package.md`에 남긴다.

## Final verification wave

- [ ] F1. 실제 Android Studio에서 개발 흐름 검증

  - 릴리스 압축 파일로 설치한 뒤 집 서버 AVD 한 대와 실제 폰 한 대에서 각각 연결한다. Android Studio의 기기 선택, APK 설치, 실행, 브레이크포인트 정지, Logcat, 화면 확인을 재현한다. 클라이언트를 끊었다 붙인 후 앱 데이터가 남는지 확인한다. AVD와 실기기 중 어느 하나만 통과하면 전체 배포를 완료 처리하지 않는다.

- [ ] F2. 연결 격리와 복구 검증

  - 서버와 클라이언트 각각에서 포트 바인딩을 확인한다. 클라이언트에서 원래 연결된 기기를 유지한 상태로 두 원격 프로필을 사용하고, 한 연결을 끊거나 SSH를 강제 종료해 다른 기기의 동작에 영향이 없는지 확인한다. AVD 프로세스는 연결 종료 후에도 서버에서 실행 중이어야 한다.

- [ ] F3. 자원 절감과 연결 지연 측정

  - 같은 앱, 같은 Android API, 같은 작업으로 로컬 AVD와 원격 AVD에서 유휴 메모리, 앱 실행 중 개발 PC CPU 사용량, APK 설치 시간, 화면 조작 지연을 측정한다. 빌드 시간과 설치·실행 시간을 별도로 기록해 사용자가 어디에서 이득을 얻는지 판단할 수 있게 한다. LAN과 외부 SSH 경로를 따로 측정하고 장비, 네트워크, SDK 버전을 결과에 함께 남긴다.

## 7. 주요 위험과 판단 기준

| 상황 | 설계와 검증 기준 |
| --- | --- |
| 저가 호스팅 VM에 KVM이 없음 | `host doctor`에서 AVD 설치 전에 판별한다. 이 환경에서는 서버가 실기기에 접근할 수 있으면 실기기 기능만 사용 가능하다. KVM을 지원하는 요금제나 서버에서 AVD를 검증한다. |
| 헤드리스 AVD의 초기 키 승인이 막힘 | 첫 부팅 전 공개 키 등록을 기준으로 실제 지원 이미지를 확인한다. 권한 승인 없는 우회 기능으로 출시 기준을 맞추지 않는다. |
| 물리기기가 절전, 재부팅, Wi‑Fi 변경으로 끊김 | SSH 연결 장애와 기기 ADB 장애를 구분한다. 새 연결 포트 입력과 필요 시 재페어링으로 복구한다. 자동 검색 기능은 실제 반복 사용에서 불편이 확인되면 추가 검토한다. |
| 지연이 길어 화면 미러링이 버벅임 | 직접 터널을 유지하고 화면 전송에 별도 중계 서버를 추가하지 않는다. 유선 LAN과 외부 연결을 각각 측정하고, 체감 지연은 측정 조건과 함께 기록한다. |
| Android Studio와 CLI가 서로 다른 ADB를 사용 | SDK 경로를 진단에 표시한다. 기존 기기가 사라지거나 ADB가 재시작되는 문제가 없는지 버전 조합을 확인한다. |
| USB 연결만 가능한 실기기의 수요가 높음 | 후속 기술 검증에서 일반 상용폰과 서버 USB 연결로 APK 설치, 중단점, Logcat, 화면이 모두 작동해야 한다. 기존 로컬 기기와의 동시 사용과 포트 격리까지 확인하기 전에는 해당 모드를 지원으로 표시하지 않는다. |

## 8. 완료 조건

설치 문서와 배포 파일만 받은 사용자가 지원 환경에서 서버에 AVD를 만들고, 개발 PC의 Android Studio로 연결해 **설치·실행·디버깅**을 할 수 있어야 한다. 별도의 실제 폰으로도 최초 페어링부터 재연결까지 같은 흐름을 재현해야 한다. 원격 연결을 정리한 후에도 앱 상태와 기존 로컬 기기 연결이 유지돼야 한다. 그 결과를 보여 주는 검증 기록과 환경별 호환성 범위를 함께 남기면 첫 배포를 완료한다.
