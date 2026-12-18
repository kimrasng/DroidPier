# 호환성과 검증 현황

아래 환경은 첫 배포의 **검증 대상**입니다. 실제 장비에서 확인한 항목과 자동 테스트로만 확인한 항목을 구분해 기록합니다.

| 영역 | 대상 | 현재 상태 |
| --- | --- | --- |
| AVD 호스트 | Ubuntu 24.04 x86-64, systemd 사용자 서비스, KVM | Ubuntu 24.04 서버에서 API 35 AVD 실행, 루프백 포트 바인딩, 종료 시 빠른 부팅 스냅샷 저장·복원을 확인했습니다. 상세 버전은 QA 증거에 기록합니다. |
| AVD 이미지 | Google Play x86-64 API 35 (기본) | user 빌드(`ro.adb.secure=1`). `androidboot.qemu.adb.pubkey`로 넘긴 등록 키는 `device`, 다른 키는 `unauthorized`임을 확인했습니다. 키는 첫 부팅에만 기록됩니다. |
| AVD 이미지 | Google APIs x86-64 API 35 | userdebug 빌드(`ro.adb.secure=0`)라 **ADB 키 인증이 강제되지 않습니다**. 루프백 바인딩과 SSH 포워딩 제한만 보호합니다. |
| 제한된 SSH 서버 | OpenSSH 9.6p1(Ubuntu 24.04)을 권한 없이 사용자 서비스로 실행 | Tailscale 주소에서 실행, 공개 키 로그인, 할당된 ADB 포트로만 포워딩, 셸·TTY·원격/SOCKS 포워딩 거부, 할당 해제 시 연결 종료를 실서버에서 확인했습니다. |
| 개발 PC: macOS | macOS ARM64 | 웹 설치 명령(`install.sh`) → `join` → LaunchAgent → AVD `device`·부팅 완료 → 할당 해제·재할당 → `leave`까지 실제로 확인했습니다. macOS x86-64는 교차 빌드만 확인했습니다. |
| 개발 PC: Linux | Ubuntu 24.04 x86-64·ARM64 | 교차 빌드, `install.sh` 문법 검사, systemd 단위 생성 단위 테스트만 했습니다. 실제 Linux 노트북 연결은 검증하지 않았습니다. |
| 개발 PC: Windows | Windows 10·11 x86-64·ARM64 | 교차 빌드, `go vet`, PowerShell 7 파서와 macOS의 pwsh에서 `install.ps1` 다운로드·체크섬·사용자 PATH 처리(레지스트리는 대역)까지, 작업 스케줄러 XML·`icacls` 인자·OpenSSH 경로 인용 단위 테스트만 했습니다. 실제 Windows에서의 설치, 작업 등록, Windows OpenSSH 연결은 검증하지 않았습니다. |
| 개발 흐름(원격 AVD) | macOS ARM64 + Android Studio 2026.1 | 설치·실행, Logcat, `adb reverse` 왕복, Studio JDWP 프록시를 통한 중단점 적중·재개, 원격 연결 Ctrl+C·SSH 강제 종료 시 다른 기기 유지, 로컬 대비 PC 자원·지연 비교를 확인했습니다([QA 증거](../qa/evidence/2026-12-17-avd-mac.md)). Studio GUI 중단점과 Running Devices 화면 제어는 아직 확인하지 않았습니다. 에뮬레이터 모드(`emulator-55xx`)는 로컬 대역 에뮬레이터로 Device Manager의 실행 중 가상 기기 표시와 콘솔 허용 목록을 확인했고, Running Devices에는 붙지 않았습니다([자세히](studio-plugin.ko.md#원격-avd가-studio에-보이는-방식)). 실제 원격 AVD로는 아직 확인하지 않았습니다. |
| 실기기 | Android 11 이상 무선 디버깅 | 모델별 최초 페어링, 포트 변경 후 재연결, 화면 확인이 아직 실장비에서 검증되지 않았습니다. |

## 지원으로 기록하기 위한 조건

- 등록한 공개 키로 새 AVD에 접속할 수 있고, 다른 키만 사용하는 별도 ADB 환경에서는 셸과 설치가 거부됩니다(Google Play 이미지). IPv4·IPv6 리스너와 마지막 로그아웃·AVD 재시작 후 데이터 보존도 확인합니다.
- 각 OS 개발 PC에서 웹 설치 명령으로 연결하고, 재부팅·로그인 후 에이전트가 기기를 다시 연결하며, `leave`가 서비스와 프로필을 지우는지 확인합니다.
- 실기기에서 페어링용·연결용 터널을 별도로 검증하고, 연결 포트가 바뀌어도 기존 페어링으로 다시 붙습니다.
- AVD와 실기기 모두 같은 앱으로 Android Studio의 설치·실행·중단점·Logcat을 확인합니다. 화면과 입력이 Running Devices에서 동작하는지 기록하고, 필요한 조합에서는 같은 연결로 확인한 `scrcpy` 버전을 적습니다.
- 검증 결과에는 서버 OS, 클라이언트 OS, OpenSSH, Android Studio, Platform-Tools, Emulator, 이미지 리비전 또는 폰 모델·OS, 성공 및 실패 재현 결과를 기록합니다.
