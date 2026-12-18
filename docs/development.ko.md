# 개발, 빌드 및 릴리스

## 소스에서 빌드

Go 1.26.11 이상이 필요합니다. 웹 콘솔을 포함하려면 Node.js 24 이상으로 프론트엔드를 먼저 빌드합니다. Go가 빌드 결과를 실행 파일에 포함합니다.

```sh
npm ci --prefix web
npm run build --prefix web
go test ./...
go build -o bin/remote-android ./cmd/remote-android
./bin/remote-android --help
```

Windows PowerShell에서는 `go build -o bin/remote-android.exe ./cmd/remote-android`로 빌드합니다. 웹 콘솔 없이 CLI만 쓸 경우 npm 단계는 생략할 수 있습니다. 웹을 포함한 바이너리 실행에는 Node.js가 필요하지 않습니다. Android 연결에는 네이티브 OpenSSH 클라이언트와 Android Studio가 사용하는 SDK Platform-Tools가 필요합니다.

웹 화면 개발은 [웹 관리 콘솔 문서](web.ko.md#화면-개발)를 참고하세요. Android Studio 플러그인이 쓰는 `remote-android devices`·`device` 명령의 JSON 형식은 [CLI 계약](studio-plugin.ko.md#cli-계약)에 있습니다.

에뮬레이터 모드(원격 AVD를 `emulator-55xx`로 보이게 하는 경로)는 원격 AVD 없이 로컬 에뮬레이터로 확인할 수 있습니다. adb가 찾지 않는 포트에 에뮬레이터를 띄우고 SSH 터널 대신 그 포트로 직접 붙습니다.

```sh
emulator -avd <AVD> -no-window -ports 5700,5701 &
DROIDPIER_MANUAL_BRIDGE=127.0.0.1:5700 DROIDPIER_MANUAL_NAME=<AVD> DROIDPIER_MANUAL_SECONDS=600 \
  go test ./internal/client -run ManualEmulatorBridge -v
```

## 노트북용 실행 파일

웹 콘솔의 설치 명령은 콘솔에서 노트북용 실행 파일을 내려받습니다. `scripts/build-releases.sh [DIR] [VERSION]`은 macOS·Linux·Windows의 amd64·arm64 여섯 가지를 `CGO_ENABLED=0`으로 교차 빌드하고 `SHA256SUMS`를 만듭니다. `DIR`을 생략하면 콘솔의 기본 디렉터리 `~/.config/remote-android/web/releases`에 씁니다. 모든 대상은 cgo 없이 빌드되며 웹 콘솔 리소스도 포함됩니다. 파일 이름은 `remote-android_<os>_<arch>`이고 Windows만 `.exe`가 붙습니다.

```sh
npm run build --prefix web
scripts/build-releases.sh /tmp/releases
scp /tmp/releases/remote-android_* server:~/.config/remote-android/web/releases/
```

## CI와 릴리스

[CI](../.github/workflows/ci.yml)는 브랜치 푸시와 PR에서 Linux·macOS·Windows 테스트, `go vet`, 빌드와 배포 대상 교차 빌드를 실행합니다.

`v0.1.0-rc.1`이나 `v0.1.0` 형식의 태그를 푸시하면 [릴리스 워크플로](../.github/workflows/release.yml)가 CI 통과 후 macOS ARM64·x86-64, Linux x86-64·ARM64, Windows x86-64·ARM64 아카이브와 `SHA256SUMS`를 GitHub Release에 게시합니다. 접미사가 있는 태그는 사전 릴리스로 게시됩니다. 실장비 검증이 끝나기 전에는 정식 지원 버전 태그를 만들지 않습니다.
