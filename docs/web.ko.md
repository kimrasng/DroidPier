# 웹 관리 콘솔

관리자는 사용자 등록·비활성화와 비밀번호 재설정, 실제 기기 등록과 주소 변경, 기기 할당·해제를 할 수 있습니다. 등록된 AVD는 시작·중지할 수 있고, 새 AVD는 할당받을 사용자의 ADB 공개 키로 생성합니다. 일반 사용자는 로그인하면 자신에게 할당된 기기와 기존 `remote-android` CLI 연결 명령을 볼 수 있습니다.

## 콘솔 열기

호스트에서 AVD를 관리할 때는 AVD CLI와 같은 일반 사용자 계정으로, 고정 경로에 설치한 `remote-android`를 사용합니다.
소스에서 실행 파일을 만들 때는 [프론트엔드를 먼저 빌드](development.ko.md#소스에서-빌드)하세요. 배포 바이너리에는 콘솔이 포함되어 있습니다.

```sh
remote-android web init-admin admin
remote-android web serve --ssh-target home-server
```

`init-admin`은 대화형 터미널에서 초기 비밀번호를 한 번 출력합니다. `--ssh-target`은 대시보드가 개발 PC용 기기 연결 명령에 넣을 SSH 별칭입니다. 서버에 직접 브라우저가 없는 경우 개발 PC에서 다음 SSH 포워딩을 열고 <http://127.0.0.1:8080>으로 접속합니다.

```sh
ssh -N -L 127.0.0.1:8080:127.0.0.1:8080 home-server
```

웹 서비스는 루프백의 HTTP로 실행합니다. 포트가 겹치면 `web serve --listen 127.0.0.1:8081`로 변경하고 SSH 포워딩의 목적지 포트도 맞춥니다. macOS와 Windows에서도 사용자·실기기 대시보드를 로컬에서 실행할 수 있습니다. AVD 작업은 Linux 호스트에 연결한 콘솔에서 수행합니다.

사용자와 할당 정보는 사용자 설정 디렉터리의 `remote-android/web/catalog.db`에 저장합니다. `--state-dir`로 바꿀 때는 초기화·실행에 같은 경로를 지정합니다. 비밀번호는 해시로 저장되고, 웹 세션은 서버가 재시작되거나 계정이 비활성화되거나 비밀번호가 바뀌면 만료됩니다. 초기 관리자 비밀번호를 잊은 경우 웹 서버를 종료한 뒤 `remote-android web reset-admin admin`을 실행합니다.

## 기기 관리

왼쪽 메뉴에서 **기기**, **사용자**(관리자), **내 계정** 화면을 오갈 수 있습니다. 기기와 사용자는 각 화면 오른쪽 위의 **기기 추가**, **사용자 추가** 버튼으로 등록합니다. 기기 카드의 연결 명령은 복사 버튼으로 가져올 수 있습니다. 화면 오른쪽 위의 달 모양 버튼에서 라이트·다크·시스템 설정 테마를 고를 수 있으며, 선택은 이 브라우저에 저장됩니다.

1. **사용자** 화면에서 멤버를 추가합니다. 멤버는 자신의 **내 계정** 화면에서 SDK의 `adbkey.pub`를 등록할 수 있습니다.
2. **실제 기기**는 무선 디버깅 화면의 IP와 연결 포트로 등록하고, 기기 카드에서 할당합니다. 연결 포트가 바뀌면 기기 카드의 **주소 수정**으로 갱신합니다. 최초 페어링은 멤버가 CLI에서 폰에 표시된 별도 페어링 포트와 코드로 진행합니다.
3. **AVD**는 호스트에서 [SDK와 KVM을 준비](quickstart.ko.md#집-서버-또는-외부-서버의-avd)하고 서버 계정에서 SDK 라이선스에 동의한 뒤 생성합니다. **기기 추가**의 가상 기기 탭에서 AVD 이름과 API 레벨, 공개 키가 등록된 사용자를 선택합니다. SDK 다운로드가 필요한 경우 백그라운드로 실행되며, 대시보드를 새로고침해 진행 상태를 확인합니다. CLI에서 생성한 AVD도 같은 호스트 계정에서 표시됩니다.
4. AVD 생성이 실패하면 카드의 원인을 확인하고 다시 시도합니다. 생성 중 콘솔이 중단됐다면 재시작 후 호스트에 AVD가 실제로 등록됐는지 확인합니다. 이미 등록된 AVD가 있으면 기존 기기 카드에서 할당 상태를 확인하고 필요에 따라 직접 할당합니다.

**웹 할당은 대시보드의 표시 범위를 제어합니다.** 기존 SSH 권한이나 Android 게스트의 ADB 키·폰 페어링은 웹에서 할당을 변경하거나 계정을 비활성화해도 바뀌지 않습니다. 기기를 다른 사용자에게 넘길 때는 서버의 SSH 접근과 기기의 기존 ADB 권한을 별도로 정리해야 합니다.

## 웹 인터페이스

폼은 같은 출처에 `application/x-www-form-urlencoded`로 제출합니다. 로그인 이후의 변경 요청은 세션 쿠키와 페이지의 CSRF 값이 필요하며, 성공하면 대시보드로 리다이렉트됩니다.

| 작업 | 경로 |
| --- | --- |
| 대시보드·로그인 화면 | `GET /`, `GET /login` |
| 로그인·로그아웃 | `POST /login`, `POST /logout` |
| 내 비밀번호·공개 키 | `POST /account/password`, `POST /account/key` |
| 관리자: 사용자 추가·상태·비밀번호·공개 키 | `POST /users/add`, `/users/state`, `/users/password`, `/users/key` |
| 관리자: 실기기 등록/수정·기기 할당 | `POST /devices/phone`, `/devices/assign` |
| 관리자: AVD 생성·시작/중지 | `POST /avds/create`, `/avds/state` |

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
