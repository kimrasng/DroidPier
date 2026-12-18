# DroidPier

한국어 | [English](README.en.md)

**내 서버에서 Android 에뮬레이터를 실행하고, 가벼워진 노트북에서 개발하세요.**

DroidPier는 직접 운영하는 집 서버나 호스팅 서버의 Android 가상 기기(AVD)를 SSH로 개발 PC에 연결합니다. 에뮬레이터의 CPU·GPU·메모리 부담을 서버로 옮기고, Android Studio와 앱 소스, Gradle 빌드는 PC에서 사용합니다. 서버가 접근할 수 있는 Android 실기기도 무선 디버깅으로 연결할 수 있습니다.

> **개발 중:** Ubuntu 서버의 AVD 실행과 Google Play 이미지의 ADB 키 인증, macOS 노트북의 한 줄 연결은 실장비에서 확인했습니다. Linux·Windows 노트북, Android Studio 디버깅과 실기기 연결은 아직 검증 전입니다. [검증 현황](docs/compatibility.md)을 확인하세요.

## 이런 분께

- 노트북에서 Android Studio와 에뮬레이터를 함께 실행하기 부담스러운 분
- 집이나 직접 관리하는 서버의 자원을 활용하고 싶은 분
- 여러 원격 기기를 CLI로 연결하고 웹에서 관리하고 싶은 분

## 동작 구조

```mermaid
flowchart LR
    PC["개발 PC<br/>Android Studio · ADB · Gradle"] -->|"SSH 터널"| Server["내 서버<br/>remote-android"]
    Server --> AVD["Android 에뮬레이터 · AVD"]
    Server -->|"사설 네트워크"| Phone["Android 실기기<br/>무선 디버깅"]
```

앱 빌드는 개발 PC에서 실행됩니다. 원격 Gradle 빌드는 제공하지 않습니다. 실기기는 서버에서 해당 기기의 IP와 무선 디버깅 포트에 접근할 수 있어야 합니다.

## 빠른 시작: 웹 콘솔에서 한 줄로 연결

서버에 [웹 콘솔](docs/web.ko.md)을 Tailscale 주소로 열어 두면, 사용자는 초대 링크로 가입한 직후(또는 **내 계정**에서) 표시되는 명령 한 줄로 개발 PC를 연결합니다. SSH 설정이나 서버 계정은 필요 없습니다.

```sh
# macOS·Linux
curl -fsSL http://100.71.97.35:8080/install.sh | sh -s -- <토큰>
```

```powershell
# Windows PowerShell
& ([scriptblock]::Create((irm http://100.71.97.35:8080/install.ps1))) '<토큰>'
```

명령은 `remote-android`를 설치하고 Android Studio의 ADB 공개 키와 노트북 전용 SSH 키를 등록한 뒤, 할당된 기기를 백그라운드(macOS LaunchAgent, Linux systemd 사용자 서비스, Windows 작업 스케줄러)에서 계속 연결합니다. 노트북 키는 할당된 기기로의 포워딩만 할 수 있고, 할당을 해제하면 바로 철회됩니다. 연결 해제는 `remote-android leave`입니다. 자세한 내용은 [빠른 시작](docs/quickstart.ko.md#웹-콘솔로-한-줄-연결-권장)을 참고하세요. Android Studio 2026.1 이상이 있으면 [DroidPier 플러그인](docs/studio-plugin.ko.md#android-studio-플러그인)도 설치되어, 할당된 기기가 Device Manager에 `dev35 · DroidPier`처럼 표시되고 그 자리에서 시작·중지·연결할 수 있습니다.

## 빠른 시작: 서버의 AVD

개발 PC와 서버에 `remote-android`를 준비합니다. [릴리스 페이지](https://github.com/kimrasng/DroidPier/releases)에 사용 가능한 파일이 없다면 [소스에서 빌드](docs/development.ko.md)하세요. 개발 PC에는 OpenSSH와 Android Studio가 사용하는 SDK Platform-Tools가 필요합니다.

1. **서버 준비:** Ubuntu 24.04 x86-64에서 SSH, KVM, Java와 Android SDK 명령줄 도구를 준비하고 진단합니다. 외부 서버라면 KVM 사용 가능 여부도 확인하세요.

   ```sh
   remote-android host doctor
   ```

2. **AVD 생성 및 시작:** 개발 PC에서 Android Studio가 사용하는 `adbkey.pub` 공개 키를 서버에 전달한 뒤 실행합니다. 개인 키는 전달하지 않습니다. 바이너리는 systemd가 사용할 수 있는 고정 경로에 설치하세요. 기본 이미지는 ADB 키 인증을 강제하는 Google Play 이미지이며, AVD는 첫 부팅 때 등록한 키 하나만 신뢰합니다.

   ```sh
   remote-android avd create dev35 --api 35 --adb-public-key ./adbkey.pub
   remote-android avd start dev35
   remote-android avd status dev35
   ```

3. **개발 PC에서 연결:** 웹 콘솔을 쓰지 않을 때는 SSH 설정에 등록한 서버 별칭과 위에서 확인한 ADB 포트를 사용합니다. `5555`는 예시입니다.

   ```sh
   remote-android profile add dev35 --ssh home-server --avd-port 5555
   remote-android connect dev35
   ```

연결 후 Android Studio에서 표시된 기기를 선택해 실행 또는 디버깅합니다. `Ctrl+C`로 PC의 연결을 종료하고, AVD를 중지하려면 서버에서 `remote-android avd stop dev35`를 실행합니다. 중지할 때 빠른 부팅 스냅샷을 저장해 다음 시작이 빨라지고 데이터도 유지됩니다.

SSH 설정, SDK 준비, 실기기 페어링과 문제 해결은 [빠른 시작 문서](docs/quickstart.ko.md)를 참고하세요.

## 웹 관리 콘솔

관리자는 웹 콘솔에서 사용자와 기기 할당을 관리하고 AVD를 생성·시작·중지·키 교체할 수 있습니다. 사용자는 관리자가 보낸 1회용 **초대 링크**로 직접 비밀번호를 정해 가입하고, 가입 직후 표시되는 설치 명령 한 줄로 노트북을 연결합니다. 비밀번호 재설정과 첫 관리자 설정(`web init-admin`)도 링크로 합니다. SMTP를 설정하면 링크를 메일로 보낼 수 있습니다. [웹 콘솔 사용법](docs/web.ko.md)

설치 명령으로 연결한 노트북의 SSH 포워딩 권한은 웹 할당을 따르며, 할당 해제·계정 비활성화·노트북 연결 해제 시 바로 철회됩니다. 콘솔 밖에서 만든 서버 SSH 계정의 권한과, 이미 부팅된 AVD가 신뢰하는 ADB 키는 바뀌지 않습니다(키 교체는 데이터 초기화가 필요합니다).

## 현재 상태와 로드맵

- [x] SSH 연결 CLI, 기기 프로필 및 실기기 무선 디버깅 연결 구현
- [x] Linux AVD 관리와 웹 관리 콘솔 구현
- [x] 웹 콘솔 설치 명령으로 macOS·Linux·Windows 노트북 연결 구현 (macOS 실장비 확인)
- [x] 자동 테스트와 CI·릴리스 워크플로 구성
- [ ] 실제 Ubuntu/KVM 서버에서 AVD 생성, 실행 유지 및 데이터 보존 검증 (실행·스냅샷 보존 확인, 기록 정리 중)
- [x] AVD 공개 키 인증과 미등록 키 거부 검증 (Google Play API 35 이미지)
- [ ] Linux·Windows 노트북 실장비 연결 검증
- [ ] 실기기 페어링·재연결 및 Android Studio 실행·디버깅 검증
- [ ] 실제 환경의 호환성과 성능 측정 결과 공개

체크된 항목은 구현을 뜻하며 실환경 지원을 보증하지 않습니다. 검증 기준은 [호환성 문서](docs/compatibility.md)와 [검증 절차](qa/README.md)에 있습니다.

## 문서

- [빠른 시작과 문제 해결](docs/quickstart.ko.md)
- [웹 관리 콘솔](docs/web.ko.md)
- [Android Studio 연동과 CLI 계약](docs/studio-plugin.ko.md)
- [호환성과 검증 현황](docs/compatibility.md)
- [개발·빌드·릴리스](docs/development.ko.md)
- [구현 계획](plan.md)

## 라이선스

[Apache License 2.0](LICENSE) · Copyright 2026 Dohyun Kim. 프로젝트 고지는 [NOTICE](NOTICE)를 참고하세요.
