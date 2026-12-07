# DroidPier

DroidPier는 사설망의 Android 기기를 SSH로 연결해 개발 PC의 Android Studio에서 사용할 수 있게 하는 `remote-android` CLI입니다. 앱 소스와 Gradle 빌드는 개발 PC에 두고, 서버에서 AVD를 실행하거나 서버가 접근할 수 있는 실기기를 연결합니다.

현재는 개발 단계입니다. Go 테스트와 플랫폼별 빌드를 수행할 수 있으며, 실제 Ubuntu/KVM·Android Studio·실기기 조합은 [검증 현황](docs/compatibility.md)에 기록합니다.

## 개발 시작

Go 1.26.11 이상으로 빌드합니다. 웹 콘솔을 소스에서 빌드할 때는 Node.js 24 이상이 필요합니다. 먼저 프론트엔드를 빌드하면 Go가 그 결과물을 실행 파일에 포함합니다.

```sh
npm ci --prefix web
npm run build --prefix web
go test ./...
go build -o bin/remote-android ./cmd/remote-android
./bin/remote-android --help
```

Windows PowerShell에서는 `go build -o bin/remote-android.exe ./cmd/remote-android`로 빌드합니다. 웹 콘솔 없이 CLI만 쓸 경우 npm 단계는 생략할 수 있습니다. 배포 바이너리는 웹을 포함하며 실행 시 Node.js가 필요하지 않습니다. Android 연결에는 네이티브 OpenSSH 클라이언트와 Android Studio가 쓰는 SDK Platform-Tools가 필요합니다.

- [한국어 빠른 시작](docs/quickstart.ko.md)
- [웹 관리 콘솔](docs/web.ko.md): 사용자, 기기 할당, AVD 생성·시작·중지
- [호환성 및 실장비 검증 현황](docs/compatibility.md)
- [실장비 검증 절차](qa/README.md)
- [기능 범위와 배포 완료 조건](plan.md)

## CI 및 릴리스

GitHub 저장소에 연결한 뒤 브랜치 푸시와 PR에서 [CI](.github/workflows/ci.yml)가 Linux·macOS·Windows의 테스트, `go vet`, 빌드와 배포 대상 교차 빌드를 실행합니다.

`v0.1.0-rc.1`이나 `v0.1.0` 형식의 태그가 GitHub에 푸시되면 [Release](.github/workflows/release.yml)가 CI를 다시 통과한 뒤 macOS ARM64·x86-64, Linux x86-64, Windows x86-64 아카이브와 `SHA256SUMS`를 GitHub Release에 올립니다. 접미사가 있는 태그는 사전 릴리스로 게시됩니다. 실장비 검증이 끝나기 전에는 정식 지원 버전 태그를 만들지 않습니다.
