# Android Studio 연동과 CLI 계약

Android Studio 플러그인 같은 IDE 연동은 노트북의 `remote-android` CLI를 하위 프로세스로 실행해 기기 목록과 상태를 읽고, 기기를 시작·중지·연결합니다. 이 문서는 [DroidPier 플러그인](#android-studio-플러그인)의 설치와 사용법, 그리고 플러그인이 쓰는 [CLI 계약](#cli-계약)을 설명합니다. 계약은 `version` 필드로 구분하며, 필드를 더하는 변경은 같은 버전에서 할 수 있고 의미나 형식을 바꾸면 버전을 올립니다.

## Android Studio 플러그인

DroidPier 플러그인은 웹 콘솔에서 할당받은 AVD와 실기기를 Android Studio의 **Device Manager**에 `dev35 · DroidPier`처럼 항상 표시합니다. 중지되었거나 연결되지 않은 기기도 목록에 남고, 그 자리에서 시작·중지와 연결·연결 해제를 할 수 있습니다. 연결된 기기는 실제 adb 기기와 같은 항목이 되어 Run·Debug 대상 목록에도 같은 이름으로 나타납니다. Firebase Device Streaming과 같은 Studio 확장 지점(기기 프로비저너)을 씁니다.

플러그인은 노트북의 `remote-android`를 실행할 뿐 웹 콘솔이나 서버에 직접 접속하지 않습니다. 그래서 노트북이 [설치 명령](web.ko.md#노트북-한-줄-연결)으로 연결되어 있어야 합니다.

### 설치

웹 콘솔의 설치 명령(`install.sh`, `install.ps1`)이 `remote-android`를 설치하고 노트북을 연결한 뒤, 찾은 모든 Android Studio 2026.1 이상에 플러그인을 넣습니다.

| 개발 PC | 찾는 위치 | 설치 위치 |
| --- | --- | --- |
| macOS | `~/Library/Application Support/Google/AndroidStudio*` | `…/AndroidStudio<버전>/plugins/droidpier-studio` |
| Linux | `~/.local/share/Google/AndroidStudio*`, `~/.config/Google/AndroidStudio*` | `~/.local/share/Google/AndroidStudio<버전>/droidpier-studio` |
| Windows | `%APPDATA%\Google\AndroidStudio*` | `…\AndroidStudio<버전>\plugins\droidpier-studio` |

내려받은 파일은 웹 콘솔이 계산한 SHA-256과 비교하고, 이전 버전은 지운 뒤 새 버전으로 바꿉니다. 끝나면 "Android Studio를 다시 시작하면 DroidPier 기기가 Device Manager에 표시됩니다."가 출력됩니다. **Studio를 다시 시작해야** 플러그인이 로드됩니다. Studio 설정 폴더가 없거나(한 번도 실행하지 않음) 콘솔에 플러그인 파일이 없으면 안내만 출력하고 건너뛰며, 노트북 연결에는 영향이 없습니다. 나중에 설치 명령을 다시 실행하면 설치됩니다. Windows에서 Studio가 실행 중이라 이전 파일이 잠겨 있으면 경고가 나오니, Studio를 종료하고 다시 실행하세요.

직접 설치하려면 `http://<콘솔>/download/droidpier-studio.zip`을 내려받아 Studio의 **Settings → Plugins → ⚙ → Install Plugin from Disk…**에서 선택합니다. 제거는 같은 화면에서 **Uninstall**을 누릅니다. `remote-android leave`는 플러그인을 지우지 않습니다.

관리자는 `scripts/build-releases.sh`로 실행 파일과 함께 플러그인을 빌드합니다. 설치된 Android Studio와 그 안의 JBR(JDK 21)로 컴파일하므로, Studio가 기본 위치(`/Applications/Android Studio.app`, `/opt/android-studio`, `~/android-studio`)에 없으면 `ANDROID_STUDIO_PATH`, 필요하면 `JAVA_HOME`을 지정합니다. 찾지 못하면 경고를 출력하고 플러그인만 건너뜁니다(`DROIDPIER_SKIP_STUDIO_PLUGIN=1`로 끌 수 있습니다). 결과는 릴리스 디렉터리의 `droidpier-studio.zip`이며 `SHA256SUMS`에도 들어갑니다. 웹 콘솔은 이 파일을 `GET /download/droidpier-studio.zip`과 `GET /download/droidpier-studio.zip.sha256`으로 내려 줍니다.

### Device Manager에서 쓰기

| 기기 상태 | 표시 | ▶ 버튼 | ■ 버튼 |
| --- | --- | --- | --- |
| AVD 중지됨 | 중지됨 | **시작**: 웹 콘솔에서 시작하고 에이전트에 연결을 요청한 뒤 adb에 나타날 때까지 최대 4분 기다립니다. | — |
| AVD 실행 중, 이 노트북에 미연결 | 실행 중 · 연결 안 됨 | **연결** | **중지** |
| AVD 연결됨 | 실행 중 · 연결됨 (adb 기기와 연결) | — | **중지**: 서버에서 AVD를 중지합니다(빠른 부팅 스냅샷 저장). |
| 실기기 | 연결 안 됨 / 연결됨 | **연결** | **연결 해제**: 이 노트북에서만 끊습니다. |

시작·중지·연결 중에는 `시작 중…`, `연결 중…`처럼 진행 상태가 보입니다. 서버 오류, `unauthorized`(AVD가 이 노트북의 ADB 키를 신뢰하지 않음), 백그라운드 에이전트 중지 같은 문제는 기기 행의 경고 아이콘과 상태 문구로 표시됩니다.

Device Manager 툴바의 **DroidPier** 메뉴(Tools 메뉴에도 있음)에는 **새로 고침**, **화면 보기…**, **웹 콘솔 열기**, **DroidPier 창 열기**, **설정…**이 있습니다. 기기별 메뉴(⋮)는 Studio가 정한 항목만 보여 주므로 DroidPier 동작은 툴바와 DroidPier 창에 있습니다.

연결된 기기는 플러그인이 adb 시리얼(`emulator-55xx`, `127.0.0.1:<포트>`)로 adb 기기를 먼저 가져갑니다(우선순위 150, 로컬 에뮬레이터 100·Device Streaming 120보다 높음). 그래서 이름 없는 `Google sdk_gphone64_…` 행이 따로 생기지 않습니다. 에이전트가 CLI 목록보다 먼저 기기를 붙여도, 플러그인은 그 시리얼이 DroidPier 기기일 수 있으면 목록을 한 번 더 읽고 판단합니다.

### DroidPier 창과 설정

오른쪽의 **DroidPier** 도구 창에는 웹 콘솔 사용자·주소, 백그라운드 에이전트 상태, 기기 표(종류·API·상태·adb 시리얼)가 있고, 선택한 기기를 시작·중지·연결·연결 해제하거나 화면을 볼 수 있습니다. 노트북이 연결되지 않았거나 CLI가 없거나 오래된 버전이면, 웹 콘솔의 **내 계정 → 노트북 연결 → 설치 명령 만들기**로 연결하는 방법을 보여 줍니다. 이런 상태가 처음 감지되면 알림도 한 번 띄웁니다.

**Settings → Tools → DroidPier**에서 `remote-android` 경로를 지정할 수 있습니다. 비워 두면 [CLI 찾기](#cli-찾기) 순서대로 찾고, 그다음 `/opt/homebrew/bin`, `/usr/local/bin`도 확인합니다(Dock에서 실행한 Studio는 셸의 PATH를 물려받지 않기 때문입니다). 개발·테스트용으로 `DROIDPIER_CLI` 환경 변수도 쓸 수 있으며, 설정 값이 우선합니다.

플러그인은 `remote-android devices --json --watch`를 하나 실행해 두고 그 스냅샷으로 모든 프로젝트 창을 갱신합니다. 90초 동안 아무 줄도 없으면 다시 시작하고, `--watch`를 모르는 CLI면 15초마다 `devices --json`을 실행합니다. 웹 콘솔에 닿지 않으면(`offline`) 마지막 목록을 유지한 채 오류를 표시합니다. CLI 실행은 모두 백그라운드 스레드에서 하므로 IDE가 멈추지 않습니다.

### 화면 보기

원격 AVD는 기본적으로 에뮬레이터(`emulator-55xx`)로 연결되며, [아래 설명](#원격-avd가-studio에-보이는-방식)처럼 Studio의 Running Devices에 화면이 나오지 않습니다. **화면 보기**는 다음 순서로 동작합니다.

1. `scrcpy`가 PATH(또는 `/opt/homebrew/bin`, `/usr/local/bin`)에 있으면 `scrcpy -s <시리얼> --window-title "<이름> · DroidPier"`를 실행합니다. Studio SDK의 adb를 `ADB` 환경 변수로 넘깁니다. 에뮬레이터 연결을 그대로 쓰므로 권장합니다.
2. scrcpy가 없고 에뮬레이터 방식이면 **실기기 방식으로 다시 연결**(`remote-android device connect NAME --as device`)을 제안합니다. 기기가 `127.0.0.1:<포트>`가 되어 Studio의 기기 미러링으로 화면을 볼 수 있지만, Studio가 에뮬레이터로 인식하지 않아 에뮬레이터 확장 제어와 `adb emu` 콘솔 명령을 쓸 수 없고, 시리얼이 바뀌어 진행 중인 디버그 세션이 끊깁니다. 다시 에뮬레이터 방식으로 쓰려면 `remote-android device connect NAME --as emulator`를 실행합니다.
3. 이미 실기기 방식이거나 실제 기기이면 Running Devices 창을 엽니다. **+** 버튼에서 기기를 고르면 미러링됩니다.

### 문제 해결

| 증상 | 확인할 것 |
| --- | --- |
| Device Manager에 DroidPier 기기가 없음 | Studio를 다시 시작했는지, **Settings → Plugins**에서 DroidPier가 켜져 있고 호환되는지 확인합니다. DroidPier 창의 상태 문구를 봅니다. |
| "remote-android를 찾을 수 없습니다" | 설치 명령을 실행했는지, 다른 위치에 설치했다면 **Settings → Tools → DroidPier**에 경로를 지정합니다. |
| "업데이트가 필요합니다" | `devices --json`을 지원하지 않는 이전 CLI입니다. 웹 콘솔에서 설치 명령을 새로 만들어 다시 실행합니다. |
| "노트북이 연결되어 있지 않습니다" | `not_linked`·`unauthorized`입니다. 웹 콘솔의 **내 계정 → 노트북 연결**에서 설치 명령을 실행합니다. |
| "백그라운드 에이전트가 실행 중이 아닙니다" | 연결 버튼은 `agent_not_running`으로 실패합니다. 터미널에서 `remote-android agent`를 실행하거나 설치 명령을 다시 실행합니다. 로그 위치는 [웹 콘솔 문서](web.ko.md#설치-명령-발급과-실행)에 있습니다. |
| 계속 "연결됨 · adb 확인 중" | CLI는 연결됐다고 하지만 Studio의 adb에 그 시리얼이 없습니다. `adb devices -l`로 확인하고, DroidPier 창에서 **연결 해제 → 연결**을 누릅니다. Studio가 쓰는 adb 서버와 에이전트가 등록한 adb 서버가 같은지(포트 5037) 확인합니다. |
| 이름 없는 `Google sdk_gphone64_…` 행이 따로 보임 | 플러그인이 시리얼을 알기 전에 다른 확장이 기기를 가져간 경우입니다. **DroidPier → 새로 고침** 후 연결 해제 → 연결로 다시 붙입니다. |
| "인증 필요" | AVD가 첫 부팅 때 등록된 다른 ADB 키만 신뢰합니다. 관리자에게 [키 교체](web.ko.md#1-avd--adb-키-1개-첫-부팅-시-고정)를 요청합니다. |
| 그 밖의 오류 | **Help → Show Log in Finder/Explorer**의 `idea.log`에서 `DroidPier`를 찾고, 터미널에서 `remote-android devices --json`의 출력을 확인합니다. |

### 지원 버전

- Android Studio 2026.1(빌드 261.26222 이상, `261.*`). macOS·Linux·Windows에서 같은 파일을 씁니다.
- 기기 프로비저너는 Android Studio 내부 API로, 공개·안정 API가 아닙니다. 그래서 플러그인은 Studio의 메이저 버전마다 다시 빌드하며, 더 새로운 Studio에서는 호환되지 않음으로 표시되고 꺼집니다. 관리자가 새 Studio로 `build-releases.sh`를 다시 실행하고 사용자가 설치 명령을 다시 실행하면 갱신됩니다.
- CLI 계약 `version` 1을 지원합니다.

### 개발

```sh
cd studio-plugin
./gradlew test          # JSON 해석, CLI 찾기, 상태 표시, 가짜 CLI로 프로세스 처리
./gradlew buildPlugin   # build/distributions/droidpier-studio-<버전>.zip
./gradlew runIde -PfakeCli=dev/fake-remote-android   # 별도 설정의 샌드박스 Studio
DROIDPIER_REAL_CLI=/path/to/remote-android ./gradlew test   # 실제 CLI와 계약 확인
```

로컬에 설치된 Android Studio(`gradle.properties`의 `studioPath`, 또는 `ANDROID_STUDIO_PATH`)로 컴파일하므로 IDE를 내려받지 않습니다. `dev/fake-remote-android`는 계약을 흉내 내는 셸 스크립트로, 상태를 `FAKE_DROIDPIER_STATE` 디렉터리에 기기별 파일로 저장하고 `FAKE_DROIDPIER_MODE=not_linked|old`로 오류 상태를 만들 수 있습니다.

## 원격 AVD가 Studio에 보이는 방식

웹 콘솔로 연결한 노트북의 에이전트는 할당된 AVD를 **에뮬레이터로** 보이게 합니다(기본값).

- 로컬 adb가 에뮬레이터를 찾는 포트 범위(콘솔 5554~5584, adb 5555~5585)에서 비어 있는 쌍을 **위쪽부터** 골라(`emulator-5584`, `emulator-5582`, …) 엽니다. 로컬에서 새로 띄우는 에뮬레이터는 5554부터 아래쪽을 쓰므로 겹치지 않습니다. 쓰려는 쌍이 IPv4·IPv6 어느 쪽이든 사용 중이면 다음 쌍을 씁니다.
- adb 포트는 SSH 터널을 통해 서버 AVD의 adbd로 이어지고, 에이전트가 로컬 adb 서버에 에뮬레이터 등록(`host:emulator:<port>`)을 요청합니다. adb 서버가 재시작돼도 다시 등록합니다.
- 콘솔 포트는 **콘솔 프록시**입니다. Studio와 `adb emu`가 보내는 로컬 `~/.emulator_console_auth_token` 값으로 인증하고(파일이 없으면 인증 없이 허용), 서버 AVD의 콘솔에는 서버의 토큰으로 인증합니다. 서버 토큰은 할당된 사용자의 노트북에만 전달되며 권한 600인 프로필 파일에 저장됩니다.
- 콘솔 명령은 허용 목록만 전달합니다: `ping`, `help`, `avd name|id|status|heartbeat|windowtype`, `rotate`, `geo`, `event`, `sensor`, `power`, `finger`, `sms`, `gsm`, `network status`, `redir list`. 수명 주기 명령(`kill`, `restart`, `crash`, `qemu`, `avd stop|start|pause|snapshot|bugreport`)은 `KO: blocked by DroidPier: …`로, 그 밖의 목록에 없는 명령(`redir add|del` 등)은 `KO: command not allowed through DroidPier`로 거부합니다. AVD의 시작·중지는 서버의 systemd 서비스와 빠른 부팅 스냅샷을 지키기 위해 웹 콘솔이나 `remote-android device start|stop`으로만 합니다.
- 연결을 끊을 때는 포트만 닫습니다. adb는 포트가 닫힌 `emulator-*`를 바로 목록에서 지웁니다. 서버 AVD를 종료하는 `emu kill`은 보내지 않습니다.

Android Studio 2026.1에서 확인한 동작:

| 기능 | 결과 |
| --- | --- |
| `adb devices` | `emulator-5584 device` |
| `adb -s emulator-5584 emu avd name` | 서버의 AVD 이름 |
| Device Manager | 실행 중인 가상 기기(API, 아키텍처 표시)로 나타납니다. 로컬 AVD 폴더가 없으므로 이름은 기기 모델명으로 보일 수 있습니다. |
| 앱 설치·실행·Logcat·디버깅 | adb를 그대로 쓰므로 동작합니다. Studio가 기기에 프로세스 추적 에이전트를 설치하는 것도 확인했습니다. |
| Running Devices(화면 표시) | **표시되지 않습니다.** Studio는 에뮬레이터 화면을 로컬 발견 파일과 에뮬레이터 gRPC로 가져오는데, 원격 AVD에는 발견 파일이 없습니다. 발견 파일을 직접 만들어도 붙지 않았습니다. |

에뮬레이터 gRPC 포트를 터널로 넘기는 방법은 쓰지 않습니다. Studio의 에뮬레이터 화면은 압축하지 않은 프레임(예: 540×1200 RGB 한 장에 약 1.9 MB, 30 fps에 약 58 MB/s)을 주고받아 Tailscale·인터넷 구간에서 쓸 수 없고, Studio 내부의 발견 방식에 기대야 해 버전마다 깨질 수 있습니다. 화면이 필요할 때는 다음 중 하나를 씁니다.

- `scrcpy -s emulator-5584`: 같은 adb 연결로 H.264 화면을 보여 줍니다.
- `remote-android device connect NAME --as device`: AVD를 `127.0.0.1:<port>` 기기로 연결합니다. Studio의 실제 기기 미러링(H.264)으로 화면을 볼 수 있는 경로이지만, 이 방식에서는 Studio가 에뮬레이터로 인식하지 않습니다. 에이전트 전체 기본값은 `remote-android agent --as device`로 바꿀 수 있습니다.

## CLI 계약

### CLI 찾기

플러그인은 다음 순서로 실행 파일을 찾습니다. 설치 스크립트가 쓰는 경로이며 바꾸지 않습니다.

1. macOS·Linux `~/.local/bin/remote-android`
2. Windows `%LOCALAPPDATA%\Programs\remote-android\remote-android.exe`
3. `PATH`의 `remote-android`

### 공통 규칙

- `--json`을 주면 결과는 표준 출력에 JSON 한 개(감시 모드는 한 줄에 하나)로 씁니다. 사람이 읽는 메시지는 표준 오류로만 씁니다.
- 실패하면 종료 코드가 0이 아니고, `--json`이면 표준 출력에 `{"error":"사람이 읽는 메시지","code":"…"}`를 씁니다.

| code | 의미 |
| --- | --- |
| `not_linked` | 이 PC가 웹 콘솔에 연결되지 않았습니다. 설치 명령을 실행해야 합니다. |
| `unauthorized` | 웹 콘솔이 이 노트북의 연결을 해제했습니다. |
| `offline` | 웹 콘솔에 연결할 수 없습니다(Tailscale 꺼짐, 서버 중단 등). |
| `agent_not_running` | 백그라운드 에이전트가 실행 중이 아닙니다(`device connect|disconnect`). |
| `not_found` | 할당되지 않은 기기 이름입니다. |
| `forbidden` | 권한이 없습니다(예: 할당되지 않은 AVD 시작). |
| `invalid` | 잘못된 인자입니다(예: 실제 기기에 `start`). |
| `conflict` | 서버가 지금 처리할 수 없습니다(예: 다른 AVD 작업 진행 중). |
| `server_error`, `failed` | 그 밖의 오류입니다. |

### `remote-android devices --json`

```json
{"version":1,"server":"http://100.71.97.35:8080","user":"minji","agent":{"running":true},
 "devices":[{"name":"dev35","kind":"avd","state":"running","connected":true,"serial":"emulator-5584",
             "api":35,"image":"google_apis_playstore","model":"","message":""}]}
```

- `devices`는 비어 있어도 `[]`입니다. 순서는 종류(`avd`, `phone`), 이름 순입니다.
- `kind`: `avd` 또는 `phone`.
- `state`: 서버의 기기 상태 `running`, `stopped`, `starting`, `stopping`, `error`, `unknown`. 실제 기기는 항상 `unknown`입니다.
- `connected`, `serial`: 이 노트북의 에이전트가 연결한 상태와 로컬 adb 시리얼(`emulator-55xx` 또는 `127.0.0.1:port`). 에이전트가 없으면 `false`와 `""`입니다.
- `message`: 연결 실패 원인, 이 노트북에서 연결을 끊은 경우 `disconnected on this laptop`, 또는 서버의 생성 실패 원인.
- `model`은 예약된 필드로 지금은 비어 있습니다.

### `remote-android devices --json --watch`

같은 형식의 스냅샷을 한 줄에 하나씩(NDJSON) 계속 씁니다. 내용이 바뀌면 바로, 바뀌지 않아도 최소 30초마다 씁니다. 에이전트 상태는 약 2초, 웹 콘솔은 약 10초 간격으로 확인합니다. 웹 콘솔에 닿지 않으면 `{"error":…,"code":"offline"}` 줄을 쓰고 계속 재시도합니다. 연결이 해제되면(`unauthorized`) 끝납니다.

플러그인은 표준 입력을 파이프로 열어 두어야 합니다. 표준 입력이 닫히거나 SIGTERM을 받으면 종료합니다.

### `remote-android device start|stop NAME [--json]`

할당된 AVD를 웹 콘솔에서 시작·중지합니다. 멤버는 자기에게 할당된 AVD만, 관리자는 모든 AVD를 제어할 수 있습니다. 성공하면 `{"ok":true,"device":{…devices의 항목…}}`를 씁니다. 시작 직후 `state`는 보통 `starting`이고 부팅을 마치면 `running`이 됩니다.

### `remote-android device connect|disconnect NAME [--as emulator|device] [--json]`

실행 중인 에이전트에게 기기를 (다시) 연결하거나 이 노트북에서만 연결을 끊으라고 요청합니다. `disconnect`는 에이전트가 다시 `connect`할 때까지 그 기기에 재연결하지 않습니다. `--as`는 `connect`에만 쓰며 그 AVD의 연결 방식을 바꿉니다. 성공하면 `{"ok":true,"device":{…}}`를 씁니다.

에이전트와는 설정 디렉터리의 Unix 소켓 `agent.sock`(권한 600, Windows 10 이상도 같은 방식)으로 통신합니다. 경로가 104바이트 제한을 넘으면 임시 디렉터리의 `remote-android-<uid>.sock`을 씁니다. 에이전트는 한 사용자당 하나만 실행됩니다.

### 웹 콘솔 API (노트북 인증)

CLI가 쓰는 웹 API는 노트북 인증 정보(`Authorization: Bearer`)로 호출합니다. 플러그인은 직접 호출하지 말고 CLI를 거칩니다.

| 경로 | 설명 |
| --- | --- |
| `GET /api/devices` | 할당된 기기, 상태(`state`, `api`, `image`, `message`), AVD 콘솔 토큰 |
| `POST /api/avds/state` | `{"name":"dev35","action":"start|stop"}` |
