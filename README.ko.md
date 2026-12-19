<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>안드로이드 휴대폰의 인터넷을 Mac, Windows, Linux에서 쓰세요.</strong></p>
<p align="center">
  <a href="README.md">English</a> · 한국어 &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases/latest">다운로드</a> ·
  <a href="docs/CONNECT.md#한국어">연결 가이드</a> · <a href="MANIFESTO.ko.md">선언문</a> · <a href="LICENSE">MIT</a>
</p>

zRelay는 Android 11 이상 휴대폰에 전용 Wi-Fi를 엽니다. 휴대폰에서 **모든 앱**을 켜고 노트북에서 zRelay Connect를 실행하면 앱마다 프록시를 설정하지 않아도 SSH, 화상 회의, 웹 브라우징, ping을 쓸 수 있습니다. 휴대폰 루팅이나 별도 인증서 설치는 필요 없습니다.

웹만 사용한다면 데스크톱 앱을 설치하지 않고 [PAC 주소로 연결](docs/PROXY-SETUP.ko.md#pac-주소로-연결하기)할 수 있습니다.

## 설치하기

**휴대폰** · [최신 릴리스](https://github.com/2lab-ai/zrelay/releases/latest)에서 `zRelay.apk`를 받아 설치하세요. 세 운영체제용 데스크톱 앱이 APK에 들어 있습니다. 한국어로 바꾸려면 **Settings → Language → 한국어 → Save**를 선택하세요.

**Homebrew가 있는 노트북** · Wi-Fi를 바꾸기 전에 설치하세요. [Homebrew](https://github.com/2lab-ai/homebrew-tap/blob/master/Formula/zrelay.rb)가 GitHub Releases에서 시스템에 맞는 ZIP을 받아 SHA-256 체크섬을 확인합니다. GitHub 로그인은 필요 없습니다.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

앱을 다시 열 때는 `zrelay`만 실행하세요. 명령줄 도구는 `zrelay-connect`입니다. Windows에서는 WSL 2의 실행 파일 연동을 켜고 WSL 터미널에서 설치하세요. WSL 없이 쓰려면 Windows용 ZIP을 받으세요.

**ZIP으로 설치** · GitHub 릴리스에서 ZIP을 받았다면 3단계로 이동하세요. 전용 Wi-Fi로 [휴대폰에서 직접 받으려면](docs/PROXY-SETUP.ko.md#휴대폰에서-connect-받기) 1단계부터 시작하세요.

1. 먼저 [공유를 시작하고 Wi-Fi에 연결](#연결하기)하세요. 휴대폰의 **노트북 접속 주소**를 `http://`와 포트 번호까지 노트북 브라우저에 입력하세요.
2. 안내 페이지의 **이 노트북 IP**와 휴대폰의 승인 요청 IP가 일치하면 휴대폰에서 **승인**을 누르세요. 운영체제와 CPU에 맞는 ZIP을 받으세요.
3. 휴대폰의 **Connect 다운로드 검증**이나 해당 GitHub 릴리스에서 SHA-256을 대조한 뒤 압축을 통째로 푸세요.

| 운영체제 | ZIP에서 열 파일 | 앱 사용 방법 |
|---|---|---|
| macOS 12 이상 | `zRelay.app` | 상단 메뉴 막대의 **zRelay**에서 상태 확인, 연결·해제, Tailscale 검사를 할 수 있습니다. |
| Windows 10 버전 2004 이상 | `zRelay.exe` | 최소화하면 알림 영역에 표시됩니다. 아이콘을 클릭해 다시 여세요. `wintun.dll`은 실행 파일과 같은 폴더에 두세요. |
| Linux | `zrelay` | GTK 3.24 이상이 있는 데스크톱에서 실행하세요. [Linux 네트워크 요구 사항](docs/CONNECT.md#수동-연결)을 확인하세요. |

Apple Silicon과 다른 ARM64 기기는 `arm64`, Intel·AMD x64 기기는 `amd64`를 선택하세요. Mac 앱은 임시 서명된 상태로 Apple 공증을 받지 않았습니다. Windows 앱에는 게시자 서명이 없습니다.

## 연결하기

1. **휴대폰에서 공유를 시작하세요.** Wi-Fi와 모바일 데이터를 켜고 기본 핫스팟을 끄세요. zRelay에서 **모든 앱**을 켠 뒤 **Wi-Fi 열기**를 누르세요. 공유 안내를 읽고 Wi-Fi 권한을 허용하세요.
2. **노트북을 휴대폰의 Wi-Fi에 연결하세요.** 휴대폰에서 **보기**를 눌러 암호를 확인하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요. zRelay용으로 바꾼 프록시나 PAC 설정은 원래대로 돌리세요.
3. **노트북에서 zRelay를 여세요.** 이미 앱을 설치했다면 브라우저를 열 필요가 없습니다. Mac에서 [Tailscale 호환 모드](#mac에서-tailscale-사용하기)가 필요하면 먼저 켜세요. **연결**을 누르고 처음 한 번 휴대폰에 표시된 12자리 연결 코드를 입력하세요.
4. **노트북을 승인하세요.** 승인 대기 중이면 노트북의 Wi-Fi IPv4 주소와 휴대폰 **기기 승인**에 뜬 IP가 일치할 때만 **승인**을 누르세요. 데스크톱 앱의 **휴대전화** 옆에는 휴대폰 IP가 표시됩니다. 노트북의 시스템 권한 창에서 임시 네트워크 경로와 DNS 변경을 허용하세요.

사용 중에는 앱을 켜 두세요. 마칠 때는 노트북에서 **연결 해제**를 눌러 네트워크 설정을 복원한 뒤 휴대폰에서 **공유 종료**를 누르세요.

**Mac 네트워크 상태** · 메뉴 막대에 zRelay, 인터넷(지구본), Tailscale(T), 현재 다운로드·업로드 속도가 표시됩니다. ✓는 연결됨, ×는 응답 없음 또는 꺼짐, !는 확인 필요, ?는 미확인입니다. 메뉴를 열면 각 확인 시각이 보입니다. **인터넷과 Tailscale 지금 확인**을 누르면 다시 검사합니다. **인터넷 자동 확인**을 끄면 Google과 Cloudflare에 주기적으로 HTTPS 요청을 보내지 않습니다.

**Tailscale 기기 응답이 느릴 때** · **Tailscale 기기 ping…**에서 상대 기기의 Tailscale IPv4 주소를 입력하세요. 모든 앱 모드에서는 휴대전화 응답 시간과 상대 기기의 TSMP 시간을 함께 볼 수 있습니다. **빠른 복구 · UDP**를 누른 뒤 다시 측정하세요. 모든 앱의 UDP를 초기화하므로 통화가 잠깐 끊길 수 있습니다. 기존 TCP 연결은 유지합니다. 문제가 계속되면 **전체 다시 연결**을 사용하세요.

**치지직 라이브** · 웹 프록시에서만 영상이 나온다면 **모든 앱** 연결을 유지하고 Mac 메뉴에서 **치지직 열기 · 웹 프록시**를 누르세요. Chrome, Edge 또는 Chromium의 임시 프로필이 열립니다. 로그인이 필요한 방송은 새 창에서 로그인하세요. 다른 앱의 경로는 유지됩니다.

**Mac 자동 연결** · 휴대폰 Wi-Fi에 접속할 때 Connect를 자동으로 실행하려면 메뉴 막대 앱의 연결을 해제하고 [Mac용 ZIP의 `zRelay.command`](docs/CONNECT.md#mac-wi-fi-ko)를 여세요. **자동 설정**을 선택하고 휴대폰에서 **이 Mac 기억**을 누르세요. Mac 기기 코드와 IP가 두 화면에서 모두 일치할 때만 등록하세요. macOS 관리자 승인은 연결할 때마다 필요합니다.

## Mac에서 Tailscale 사용하기

웹은 열리는데 Homebrew로 설치한 Tailscale이 제어 서버에 연결하지 못할 때 사용하세요. 휴대폰에서 **모든 앱**을 켜고, 등록한 휴대폰이 현재 Wi-Fi의 게이트웨이인지 확인하세요.

1. 이미 연결 중이라면 메뉴 막대에서 **연결 해제**를 누르세요. 터미널에서 Connect를 실행했다면 `q`와 Enter로 종료하세요. 자동 설정을 사용 중이면 `zRelay.command`를 열고 **자동 해제**를 선택하세요.
2. 상단 메뉴 막대의 **zRelay → Tailscale 호환 모드**를 켜고 **연결**을 누르세요. 연결 중에는 터널이 IPv4 기본 경로가 됩니다.
3. **연결됨 · 모든 앱**이 뜨면 **Tailscale 검사…**를 누르세요. `SystemDial connected=true`는 제어 서버까지 TCP 연결에 성공했다는 뜻입니다. 이 검사는 Tailscale 계정을 전환하거나 데몬을 재시작하지 않습니다.

로그인 상태는 `tailscale status`로, 다른 기기와의 통신은 [피어 연결 검사](docs/CONNECT.md#ping과-tailscale)로 따로 확인하세요.

## 공유 범위 선택하기

| 방식 | 적용 범위 |
|---|---|
| [모든 앱](docs/CONNECT.md#모든-앱) | 공인 IPv4와 IPv6(`2000::/3`) 목적지의 TCP·UDP 1~65535번 포트와 ICMP Echo를 임시로 휴대폰에 전달합니다. Connect가 Cloudflare DNS(`1.1.1.1`, `1.0.0.1`)를 설정합니다. |
| [웹](docs/PROXY-SETUP.ko.md#pac-주소로-연결하기) · 기본값 | HTTPS 443번을 사용하고 일반 HTTP 80번은 선택 사항입니다. PAC, 수동 설정, [전용 브라우저 창](docs/CONNECT.md#전용-브라우저-자동-설정) 중 하나를 쓰세요. |
| [개별 포트](docs/CONNECT.md#포트-전달) | 시스템 경로를 유지하면서 로컬 포트 하나를 공인 TCP·UDP 서비스에 연결하거나 휴대폰에서 ping을 한 번 보냅니다. |

모든 앱 모드는 가상 네트워크 인터페이스를 사용합니다. 자체 경로나 DNS 설정을 쓰는 앱은 다른 경로로 통신할 수 있습니다. zRelay는 VPN 암호화를 추가하지 않습니다. HTTPS, SSH 등 암호화된 통신을 사용하세요.

공인 주소로 ping을 시험하려면 Mac·Linux에서는 `ping -c 3 1.1.1.1`, Windows에서는 `ping -n 3 1.1.1.1`을 실행하세요. 휴대폰이 실제 Echo 응답을 받아야 성공합니다. 원시 IP 패킷 전달과 traceroute는 지원하지 않습니다. [연결 원리와 사용량 집계](docs/HOW-IT-WORKS.ko.md)

[브라우저 시연 영상](docs/zRelay-demo-ko.mp4) · [로그인 시 브라우저 자동 실행](docs/CONNECT.md#로그인할-때-자동-실행하기) · [터미널 사용법](docs/CONNECT.md#수동-연결)

노트북별로 승인하거나 차단하고 IP별 사용량을 확인할 수 있습니다. 시간과 데이터 한도는 공유 세션 전체에 적용됩니다. 연결 대수는 휴대폰과 Wi-Fi 하드웨어에 따라 달라집니다. 요금과 공유 한도는 통신사에서 확인하세요.

**배터리를 아끼려면** 승인 후 안내 탭을 닫고, 사용을 마치면 휴대폰에서 공유를 중지하세요. 대용량 파일을 자주 받는다면 휴대폰에서 [두 중계 방식의 속도를 비교](docs/PERFORMANCE.md#check-your-phone)해 보세요. 공유 데이터 한도를 설정하면 일반 중계 방식으로 동작합니다.

## 연결이 안 될 때

| 증상 | 먼저 확인할 내용 |
|---|---|
| Homebrew에서 `No available formula` 오류가 나거나 `zwallet`을 추천함 | `brew update`로 탭을 갱신한 다음 [설치 명령](docs/CONNECT.md#desktop-apps-ko)을 다시 실행하세요. |
| 승인 후에도 특정 사이트가 안 열림 | 노트북 안내 페이지에서 사이트를 열기 전후의 [요청·연결·응답 수치](docs/CONNECT.md#승인했는데-사이트가-안-열릴-때)를 비교하세요. |
| 폰을 잠그면 Wi-Fi 이름이 사라짐 | **설정 → 화면 잠금 → 연결 기록**을 확인하고 [Wi-Fi 연결과 인터넷 접속을 따로 검사](docs/CONNECT.md#화면-잠금-진단)하세요. |
| 암호가 매번 바뀜 | **설정 → 전용 Wi-Fi → Android 임시 핫스팟 사용**을 끄세요. |
| 대용량 전송이 느림 | **설정 → 프록시 → 이 휴대폰에서 속도 비교**로 [두 전송 방식을 비교](docs/PERFORMANCE.md#check-your-phone)하세요. 모바일 데이터를 쓰지 않습니다. |

## 개발

안드로이드 앱은 Java, C, ARM64 어셈블리로 작성했습니다. 데스크톱 앱은 Go 네트워크 엔진을 공유합니다. 화면은 macOS에서 Swift와 AppKit, Windows에서 Go와 Win32, Linux에서 C와 GTK로 구현했습니다. [Linux 빌드 환경](docs/BUILD.md)에서 `bash scripts/play-host.sh`를 실행하면 앱 서명이나 설치 없이 중계 기능을 테스트할 수 있습니다.

[APK 빌드](docs/BUILD.md) · [Android App Bundle 빌드](docs/PLAY-BUILD.md) · [성능 측정](docs/PERFORMANCE.md) · [관련 프로젝트](docs/ALTERNATIVES.md) · [버그 제보](https://github.com/2lab-ai/zrelay/issues/new)

[기여 안내](CONTRIBUTING.md) · [보안 취약점 제보](SECURITY.md) · [외부 구성 요소](THIRD_PARTY_NOTICES.md) · [개인정보 처리방침](PRIVACY.md)
