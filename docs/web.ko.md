# 웹 관리 콘솔

관리자는 초대 링크로 사용자를 추가하고, 계정 비활성화와 비밀번호 재설정 링크 발급, 실제 기기 등록과 주소 변경, 기기 할당·해제를 할 수 있습니다. 관리자가 비밀번호를 직접 정해 전달하는 단계는 없습니다. 등록된 AVD는 시작·중지할 수 있고(멤버는 자기에게 할당된 AVD만 시작·중지할 수 있습니다), 새 AVD는 할당받을 사용자의 ADB 공개 키로 생성합니다. 사용자는 **내 계정**에서 설치 명령 한 줄을 복사해 개발 PC(macOS·Linux·Windows)를 연결하고, 할당된 기기를 백그라운드에서 계속 연결된 상태로 쓸 수 있습니다.

## 콘솔 열기

호스트에서 AVD를 관리할 때는 AVD CLI와 같은 일반 사용자 계정으로, 고정 경로에 설치한 `remote-android`를 사용합니다.
소스에서 실행 파일을 만들 때는 [프론트엔드를 먼저 빌드](development.ko.md#소스에서-빌드)하세요. 배포 바이너리에는 콘솔이 포함되어 있습니다.

```sh
remote-android web init-admin
remote-android web serve --ssh-target home-server
```

`init-admin`은 비밀번호 대신 **1회용 관리자 설정 링크**(24시간 유효)를 대화형 터미널에 출력합니다. 웹 콘솔을 실행한 뒤 링크를 브라우저에서 열고 사용자 이름과 비밀번호를 정하면 첫 관리자 계정이 만들어집니다. 링크 주소는 `--public-url`, 없으면 `--listen`(기본 `127.0.0.1:8080`)으로 만듭니다. 스크립트에서 쓰려면 `--print-link`를 지정합니다. 다시 실행하면 이전 설정 링크는 무효가 됩니다. `--ssh-target`은 대시보드가 수동 연결 명령에 넣을 SSH 별칭입니다. 기본값으로 웹 서비스는 루프백(`127.0.0.1:8080`)에서만 실행합니다. 서버에 브라우저가 없다면 개발 PC에서 SSH 포워딩을 열고 <http://127.0.0.1:8080>으로 접속합니다.

```sh
ssh -N -L 127.0.0.1:8080:127.0.0.1:8080 home-server
```

포트가 겹치면 `--listen 127.0.0.1:8081`로 바꿉니다. macOS와 Windows에서도 사용자·실기기 대시보드를 로컬에서 실행할 수 있습니다. AVD 작업은 Linux 호스트에 연결한 콘솔에서 수행합니다.

사용자와 할당 정보는 사용자 설정 디렉터리의 `remote-android/web/catalog.db`에 저장합니다. `--state-dir`로 바꿀 때는 모든 `web` 명령에 같은 경로를 지정합니다. 비밀번호는 해시로 저장되고, 웹 세션은 서버가 재시작되거나 계정이 비활성화되거나 비밀번호가 바뀌면 만료됩니다. 관리자 비밀번호를 잊은 경우 웹 서버를 종료한 뒤 `remote-android web reset-admin <사용자 이름>`을 실행하면 24시간 동안 쓸 수 있는 재설정 링크가 출력됩니다. 웹 서버를 다시 실행하고 링크를 엽니다. 이전 버전의 `init-admin`이 출력한 비밀번호로 만든 계정은 그대로 로그인할 수 있습니다.

## 사용자 초대와 비밀번호 재설정

**사용자** 화면의 **사용자 초대**에서 역할(멤버·관리자), 이름 또는 메모, 이메일(선택), 유효 기간(24시간·72시간·7일, 기본 72시간)을 정해 1회용 초대 링크를 만듭니다. 링크는 만든 직후 한 번만 표시되며 복사 버튼으로 전달합니다. 받은 사람은 `/invite/<토큰>`에서 사용자 이름(소문자·숫자·하이픈 1~32자), 비밀번호(12~72바이트), 선택 항목인 이메일과 ADB 공개 키를 입력합니다. 가입하면 바로 로그인되어 **시작하기** 화면에서 OS별 노트북 설치 명령(10분 유효)을 봅니다. 기기 할당은 가입 후 관리자가 지금처럼 합니다. 역할은 초대한 관리자가 정한 값만 쓰이며, 가입 양식으로 바꿀 수 없습니다.

**초대** 목록은 대기 중·가입함·만료됨·취소됨 상태를 보여 줍니다. 대기 중인 초대는 **취소**하거나 **새 링크**(메일 설정 시 **다시 보내기**)로 다시 발급할 수 있습니다. 데이터베이스에는 토큰의 해시만 저장하므로 이전 링크를 다시 보여 줄 수 없고, 새 링크를 만들면 이전 링크는 쓸 수 없습니다.

관리자는 사용자 작업 메뉴의 **비밀번호 재설정 링크**로 1시간 동안 한 번 쓸 수 있는 `/reset/<토큰>` 링크를 만듭니다. 새 링크를 만들면 그 사용자의 이전 재설정 링크는 무효가 되고, 새 비밀번호를 정하면 그 계정의 모든 세션이 종료됩니다. 각 사용자는 **내 계정**에서 현재 비밀번호로 비밀번호를 바꾸고, 재설정 메일을 받을 이메일 주소를 등록할 수 있습니다. 관리자 계정의 재설정은 CLI의 `reset-admin`을 사용합니다.

링크 페이지는 캐시하지 않고(`Cache-Control: no-store`), 성공하면 토큰 주소에서 다른 주소로 이동합니다. 잘못된 토큰·만료·사용됨·취소됨은 모두 같은 오류 화면을 보여 주며, 링크 시도는 로그인처럼 1분당 횟수를 제한합니다.

### 메일 보내기 (선택)

SMTP를 설정하면 이메일이 있는 초대와 재설정 링크를 메일(한국어 텍스트·HTML)로도 보냅니다. 메일 설정과 관계없이 링크는 항상 화면에 표시됩니다. SMTP는 STARTTLS(기본, 587) 또는 암호화된 연결(`--smtp-tls tls`, 465)만 지원하며 평문 SMTP와 평문 인증은 거부합니다. 비밀번호는 명령줄 인자로 받지 않고 `DROIDPIER_SMTP_PASSWORD` 환경 변수나 권한 `600`인 파일에서만 읽으며, 데이터베이스에 저장하지 않습니다.

```sh
DROIDPIER_SMTP_PASSWORD='앱 비밀번호' remote-android web serve ... \
  --smtp-host smtp.example.com --smtp-user droidpier@example.com --smtp-from droidpier@example.com
# 또는 --smtp-password-file ~/.config/remote-android/smtp-password (chmod 600)
```

사설 인증 기관을 쓰는 사내 메일 서버라면 `--smtp-ca-file`로 PEM CA를 지정합니다. 메일은 1분에 10통으로 제한하고, 전송에 실패하면 화면에 원인을 표시합니다. 링크 주소는 `--public-url`을 쓰고, 없으면 관리자가 접속한 콘솔 주소를 씁니다. 받는 사람이 열 수 있도록 Tailscale 주소의 `--public-url`을 지정하세요.

### Tailscale 주소로 열기

노트북 설치 명령을 쓰려면 개발 PC가 콘솔에 직접 닿아야 합니다. `--listen`은 여러 번 지정할 수 있고, 루프백 외에는 **Tailscale 주소**(`100.64.0.0/10`, `fd7a:115c:a1e0::/48`)만 허용합니다. 콘솔은 평문 HTTP이며, 암호화는 Tailscale(WireGuard)이 담당합니다. `0.0.0.0`이나 공인·LAN 주소에서는 실행되지 않습니다.

```sh
remote-android web serve --listen 127.0.0.1:8080 --listen 100.71.97.35:8080 \
  --public-url http://100.71.97.35:8080 --ssh-target home-server
```

`--public-url`은 설치 명령에 넣을 주소입니다. 생략하면 첫 번째 Tailscale `--listen` 주소를 사용합니다. MagicDNS 이름(`http://home-server.tailnet.ts.net:8080`)을 지정해도 됩니다. 콘솔은 루프백, `--listen` 주소와 `--public-url`의 호스트 이름으로 온 요청만 받습니다(DNS 리바인딩 방지). 세션 쿠키와 CSRF 검사는 Tailscale 주소에서도 동일하게 동작합니다.

## 노트북 한 줄 연결

### 서버 준비 (한 번)

1. **제한된 SSH 서버 설정:** DroidPier는 시스템 sshd나 서버 계정을 쓰지 않고, 콘솔 계정으로 **권한 없이 실행되는 별도 OpenSSH sshd**를 사용자 서비스 `droidpier-sshd.service`로 띄웁니다. `openssh-server` 패키지의 `sshd` 실행 파일만 필요하며, 시스템 SSH 서비스는 켜지 않아도 됩니다. Tailscale SSH가 켜진 서버에서도 22번이 아닌 포트를 쓰므로 영향을 받지 않습니다.

   ```sh
   remote-android web sshd-setup --listen 100.71.97.35:2222
   ```

   상태 디렉터리의 `sshd/`에 호스트 키, `sshd_config`, `authorized_keys`를 만듭니다. 이 sshd는 공개 키 로그인만 받고, 셸·TTY·원격 포워딩·에이전트·X11을 모두 막으며(`MaxSessions 0`, `ForceCommand /bin/false`, `PermitTTY no`, `AllowTcpForwarding local`), 로컬 포워딩도 키마다 지정한 목적지로만 허용합니다. 서버 재부팅 후에도 유지하려면 `loginctl enable-linger "$USER"`가 필요합니다.

2. **노트북용 실행 파일 준비:** 설치 스크립트는 콘솔에서 `remote-android`를 내려받습니다. 저장소에서 다음을 실행하면 macOS·Linux·Windows의 amd64·arm64 여섯 가지를 cgo 없이 교차 빌드해 기본 디렉터리(`~/.config/remote-android/web/releases`)에 넣습니다. 다른 위치를 쓰면 `web serve --release-dir`로 지정합니다.

   ```sh
   npm ci --prefix web && npm run build --prefix web
   scripts/build-releases.sh                      # 또는 scripts/build-releases.sh DIR VERSION
   ```

   GitHub 릴리스 압축 파일을 쓸 때는 압축을 풀어 `remote-android_<os>_<arch>`(Windows는 `remote-android_windows_<arch>.exe`) 이름으로 넣습니다. 파일이 없고 노트북이 서버와 같은 OS·CPU이면 실행 중인 바이너리를 내려 줍니다. 설치 스크립트는 콘솔이 계산한 SHA-256과 내려받은 파일을 비교합니다. 이 검사는 전송 중 손상을 막고, 출처 확인은 Tailscale 연결이 담당합니다.

   스크립트는 설치된 Android Studio를 찾으면 Android Studio 플러그인(`droidpier-studio.zip`)도 같은 디렉터리에 만듭니다. Studio가 없는 서버에서는 경고만 출력하고 건너뛰므로, Studio가 있는 PC에서 빌드해 릴리스 디렉터리에 복사해도 됩니다([플러그인 빌드](studio-plugin.ko.md#설치)).

### 설치 명령 발급과 실행

사용자는 **내 계정 → 노트북 연결 → 설치 명령 만들기**를 누릅니다. 관리자는 **사용자** 화면의 작업 메뉴에서 **노트북 설치 명령 발급**으로 다른 사용자의 명령을 만들 수 있습니다. 명령은 10분 동안 **한 번만** 쓸 수 있고, 새로 만들면 이전 명령은 무효가 됩니다. 화면은 브라우저의 OS에 맞는 탭을 먼저 보여 주며, 세 OS의 명령을 모두 복사할 수 있습니다.

| 개발 PC | 실행 위치 | 명령 |
| --- | --- | --- |
| macOS, Linux | 터미널 | `curl -fsSL http://<콘솔>/install.sh \| sh -s -- <토큰>` |
| Windows 10·11 | PowerShell (관리자 권한 불필요) | `& ([scriptblock]::Create((irm http://<콘솔>/install.ps1))) '<토큰>'` |

토큰은 스크립트의 인자로만 전달되고, `install.sh`와 `install.ps1`에는 비밀 값이 들어 있지 않습니다. 스크립트가 하는 일은 다음과 같습니다.

1. OS와 CPU를 확인해 실행 파일을 내려받고 SHA-256을 검증합니다.
2. macOS·Linux는 `~/.local/bin/remote-android`, Windows는 `%LOCALAPPDATA%\Programs\remote-android\remote-android.exe`에 설치합니다. Windows는 사용자 PATH(HKCU)에 추가하고, macOS·Linux는 PATH에 없으면 추가 방법을 출력합니다.
3. `remote-android join <콘솔> <토큰>`을 실행합니다. `join`은 Android Studio SDK의 adb와 `adbkey.pub`을 찾아(없으면 `adb start-server`로 생성) 계정에 등록하고, 노트북 전용 SSH 키(`id_ed25519`)를 만들어 공개 키를 올립니다. 토큰은 취소할 수 있는 노트북 인증 정보로 교환되고, 콘솔이 알려 준 SSH 호스트 키를 전용 `known_hosts`에 고정합니다(최초 접속 신뢰 없음). 할당된 기기마다 프로필(`avd-<이름>`, `phone-<이름>`)을 만들며, `~/.ssh/config`는 건드리지 않습니다.
4. 백그라운드 에이전트를 등록합니다. 에이전트는 할당된 기기를 모두 연결해 두고, 끊기면 백오프로 다시 연결하며, 30초마다 콘솔에서 할당을 다시 읽습니다.
5. Android Studio 2026.1 이상을 찾으면 [DroidPier 플러그인](studio-plugin.ko.md#android-studio-플러그인)을 설치합니다. Studio를 다시 시작하면 할당된 기기가 Device Manager에 `이름 · DroidPier`로 표시됩니다. Studio나 콘솔의 플러그인 파일이 없으면 건너뜁니다.

| 개발 PC | 에이전트 | 로그 |
| --- | --- | --- |
| macOS | LaunchAgent `~/Library/LaunchAgents/com.droidpier.agent.plist` | `~/Library/Logs/DroidPier/agent.log` |
| Linux | systemd 사용자 서비스 `droidpier-agent.service` | `journalctl --user -u droidpier-agent.service` |
| Windows | 로그온 시 실행되는 작업 스케줄러 작업 `DroidPierAgent` (창 없음) | `%APPDATA%\remote-android\agent.log` |

systemd 사용자 세션이 없는 Linux(WSL 등)에서는 서비스를 등록하지 않고, 터미널에서 `remote-android agent`를 실행하라고 안내합니다. 인증 정보, 전용 키, `known_hosts`, 프로필은 사용자 설정 디렉터리의 `remote-android/`(macOS `~/Library/Application Support`, Linux `~/.config`, Windows `%APPDATA%`)에 저장합니다. Windows에서는 `icacls`로 현재 사용자만 읽을 수 있게 제한합니다.

연결을 해제하려면 개발 PC에서 `remote-android leave`를 실행합니다. 에이전트를 멈추고 서비스·작업과 웹 관리 프로필, 인증 정보, 전용 키를 지우며 콘솔에서도 철회합니다. 관리자나 사용자는 **내 계정**·**사용자 → 연결된 노트북**에서 노트북별로 **연결 해제**할 수도 있습니다.

### 접근 범위와 철회

- 각 노트북 키는 `authorized_keys`에 `restrict,port-forwarding,permitopen="127.0.0.1:<할당된 AVD의 콘솔 포트>",permitopen="127.0.0.1:<ADB 포트>"` 형태로 등록됩니다. 콘솔 포트(ADB 포트 − 1)는 노트북이 AVD를 에뮬레이터로 보이게 하는 데 쓰며, 콘솔 인증 토큰은 할당받은 사용자의 노트북에만 전달됩니다. 실제 기기는 `permitopen="<폰 IP>:*"`로 그 폰의 페어링·연결 포트만 허용합니다. 서버 자신의 주소는 실제 기기로 등록할 수 없습니다. 할당된 기기가 없는 사용자의 키는 아예 등록하지 않습니다.
- 할당 변경, 계정 비활성화, 노트북 연결 해제 시 콘솔이 `authorized_keys`를 다시 쓰고, 권한이 줄었다면 `droidpier-sshd.service`를 재시작해 기존 연결을 끊습니다. sshd는 접속할 때만 권한을 확인하기 때문입니다. 다른 노트북의 에이전트는 몇 초 안에 자동으로 다시 연결합니다.
- 콘솔 밖에서 만든 서버 SSH 계정과 기존 키 권한은 바뀌지 않습니다.

### 1 AVD = ADB 키 1개 (첫 부팅 시 고정)

AVD는 처음 부팅할 때 등록된 ADB 공개 키 **하나만** 신뢰합니다. 게스트가 첫 부팅에 키를 `/data`에 기록하고 이후에는 바꾸지 않기 때문입니다. 그래서 다른 사용자에게 다시 할당하거나 사용자의 키가 바뀌면(새 노트북 연결 포함) 그 노트북은 `unauthorized`로 표시되고, 기기 카드에 경고가 나타납니다. 관리자는 **키 교체**로 AVD의 앱·데이터와 스냅샷을 초기화하고 현재 할당된 사용자의 키로 다시 시작할 수 있습니다(CLI: `remote-android avd rekey NAME --adb-public-key PATH --wipe-data`). 되돌릴 수 없습니다.

**Google APIs 이미지는 ADB 키 인증을 강제하지 않습니다.** userdebug 빌드(`ro.adb.secure=0`)라 어떤 키로도 접속됩니다. 이 경우 보호 수단은 AVD 포트가 서버의 `127.0.0.1`에만 열리고 `permitopen`으로 제한된 키만 그 포트로 포워딩할 수 있다는 점뿐입니다. 새 AVD의 기본값은 키를 강제하는 **Google Play** 이미지입니다.

## 기기 관리

왼쪽 메뉴에서 **기기**, **사용자**(관리자), **내 계정** 화면을 오갈 수 있습니다. 기기는 **기기 추가**, 사용자는 **사용자 초대** 버튼으로 등록합니다. 화면 오른쪽 위의 달 모양 버튼에서 라이트·다크·시스템 설정 테마를 고를 수 있으며, 선택은 이 브라우저에 저장됩니다.

1. **사용자** 화면에서 멤버를 초대합니다. 멤버는 가입 직후 노트북을 연결하면 ADB 공개 키가 자동으로 등록됩니다. 가입 화면이나 **내 계정**에서 키만 직접 붙여 넣을 수도 있습니다.
2. **실제 기기**는 무선 디버깅 화면의 IP와 연결 포트로 등록하고, 기기 카드에서 할당합니다. 연결 포트가 바뀌면 **주소 수정**으로 갱신합니다. 최초 페어링은 멤버가 `remote-android pair phone-<이름> --pair-port <페어링 포트>`로 진행합니다. 에이전트가 연결을 재시도하는 중에도 실행할 수 있습니다.
3. **AVD**는 호스트에서 [SDK와 KVM을 준비](quickstart.ko.md#집-서버-또는-외부-서버의-avd)하고 SDK 라이선스에 동의한 뒤 생성합니다. **기기 추가 → 가상 기기** 탭에서 이름, API 레벨, 시스템 이미지(기본 Google Play), 공개 키가 등록된 사용자를 선택합니다. SDK 다운로드가 필요하면 백그라운드로 실행되며, 새로고침해 진행 상태를 확인합니다. CLI에서 생성한 AVD도 같은 호스트 계정에서 표시됩니다.
4. AVD 생성이 실패하면 카드의 원인을 확인하고 다시 시도합니다. 생성 중 콘솔이 중단됐다면 재시작 후 호스트에 AVD가 실제로 등록됐는지 확인합니다.

설치 명령을 쓰지 않는 사용자를 위해 기기 카드의 **연결 방법**에는 기존 `profile add`·`connect` 명령도 표시됩니다. 이 경로는 서버 SSH 계정(`--ssh-target`)을 쓰며, 웹 할당으로 권한이 바뀌지 않습니다.

## 웹 인터페이스

폼은 같은 출처에 `application/x-www-form-urlencoded`로 제출합니다. 로그인 이후의 변경 요청은 세션 쿠키와 페이지의 CSRF 값이 필요하며, 성공하면 대시보드로 리다이렉트됩니다. `/api/` 경로는 노트북의 `join`·`agent`가 쓰는 JSON API입니다.

| 작업 | 경로 |
| --- | --- |
| 대시보드·로그인 화면 | `GET /`, `GET /login` |
| 로그인·로그아웃 | `POST /login`, `POST /logout` |
| 내 비밀번호·이메일·공개 키·설치 명령 | `POST /account/password`, `/account/email`, `/account/key`, `/account/install` |
| 초대로 가입·비밀번호 재설정 (로그인 불필요) | `GET`·`POST /invite/<토큰>`, `GET`·`POST /reset/<토큰>` |
| 노트북 연결 해제 (본인 또는 관리자) | `POST /laptops/revoke` |
| 관리자: 초대 만들기·다시 발급·취소 | `POST /invites/create`, `/invites/resend`, `/invites/revoke` |
| 관리자: 사용자 상태·재설정 링크·공개 키·설치 명령 | `POST /users/state`, `/users/reset`, `/users/key`, `/users/install` |
| 관리자: 실기기 등록/수정·기기 할당 | `POST /devices/phone`, `/devices/assign` |
| 관리자: AVD 생성·키 교체 | `POST /avds/create`, `/avds/rekey` |
| AVD 시작/중지 (관리자 또는 할당받은 멤버) | `POST /avds/state` |
| 설치 스크립트·실행 파일 (인증 없음, 비밀 값 없음) | `GET /install.sh`, `/install.ps1`, `/download/remote-android?os=&arch=`, `/download/remote-android.sha256?os=&arch=`, `/download/droidpier-studio.zip`, `/download/droidpier-studio.zip.sha256` |
| 노트북 API | `POST /api/join` (설치 토큰), `GET /api/devices`, `POST /api/avds/state`, `POST /api/leave` (`Authorization: Bearer`) |

링크 페이지의 양식은 세션 대신 링크에 묶인 CSRF 값을 씁니다. 초대·재설정 토큰, 설치 토큰과 노트북 인증 정보는 `ID.비밀` 형식이며, 데이터베이스에는 비밀 부분의 SHA-256만 저장하고 상수 시간으로 비교합니다.

## 화면 개발

React 화면은 `web/src/components/`, shadcn/ui 프리미티브는 `web/src/components/ui/`에 있습니다. 프리미티브는 shadcn/ui의 [New York v4 레지스트리](https://github.com/shadcn-ui/ui/tree/e4734c7c1a09272e5fad0713cee2b35979eedad4/apps/v4/registry/new-york-v4/ui)에서 가져왔습니다. React는 Go가 내려준 화면 데이터로 렌더링하고 폼을 기존 경로에 제출합니다.

화면을 바꾼 뒤 `npm run build --prefix web`을 실행하고 Go 바이너리를 다시 빌드합니다. 빌드된 CSS와 JavaScript는 Git에 포함하지 않습니다.

### React Grab

개발 중에는 [React Grab](https://www.react-grab.com/)으로 화면 요소의 컴포넌트와 파일 위치를 복사해 에이전트에 전달할 수 있습니다. 일반 빌드와 배포 바이너리에는 포함되지 않습니다.

```sh
npm run build:dev --prefix web
go build -o bin/remote-android ./cmd/remote-android
DROIDPIER_DEV_TOOLS=1 ./bin/remote-android web serve
```

콘솔에서 요소 위에 마우스를 올리고 macOS는 `⌘C`, Windows·Linux는 `Ctrl+C`를 누릅니다. `DROIDPIER_DEV_TOOLS=1`은 React Grab이 필요한 인라인 스타일과 `www.react-grab.com` 연결만 보안 정책에서 허용하므로 신뢰할 수 있는 로컬 개발에서만 사용하세요. 개발용 빌드를 만든 뒤에는 `npm run build --prefix web`으로 일반 빌드를 다시 만듭니다.
