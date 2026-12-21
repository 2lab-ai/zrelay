<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>안드로이드 휴대폰의 인터넷을 노트북이나 다른 휴대폰에서 쓰세요.</strong></p>
<p align="center">
  <a href="README.md">English</a> · 한국어 &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases/latest">다운로드</a> ·
  <a href="docs/CONNECT.md#한국어">연결 가이드</a> · <a href="MANIFESTO.ko.md">선언문</a> · <a href="LICENSE">MIT</a>
</p>

인터넷을 쓸 기기에 맞춰 연결 방법을 고르세요. 공유하는 쪽에는 Android 11 이상 휴대폰과 모바일 데이터가 필요합니다. 요금제에서 공유를 허용하는지 확인하세요. 루팅이나 별도 인증서 설치는 필요 없습니다.

| 인터넷을 쓸 기기 | 연결 방법 |
|---|---|
| [Mac](#연결하기) | 메뉴 막대에서 휴대폰의 Wi-Fi QR 코드를 스캔하고, 양쪽 화면에 나온 Mac 기기 코드와 IP를 대조한 뒤 휴대폰에서 승인하세요. |
| [Windows 또는 Linux](docs/CONNECT.md#manual-pairing-ko) | 처음 등록할 때 휴대폰의 12자리 코드를 입력하세요. 모든 앱을 쓰려면 Connect 기기 코드와 노트북 IP를 대조하고 휴대폰에서 **한 번 승인**을 누르세요. |
| [다른 휴대폰 · 설치 없이](docs/PROXY-SETUP.ko.md#another-phone-ko) | zRelay의 QR을 스캔해 전용 Wi-Fi에 연결하세요. 처음에는 그 Wi-Fi의 웹 프록시를 설정해야 합니다. |
| [노트북 브라우저 · 설치 없이](docs/PROXY-SETUP.ko.md#pac-주소로-연결하기) | 프록시를 지원하는 브라우저에서 휴대폰의 자동 프록시 구성 주소(PAC)를 사용하세요. |

## 설치하기

**휴대폰** · [최신 릴리스](https://github.com/2lab-ai/zrelay/releases/latest)에서 `zRelay.apk`를 받아 설치하세요. 세 운영체제용 데스크톱 앱이 APK에 들어 있습니다. Mac 메뉴로 연결하려면 휴대폰 앱이 Mac 승인 결과에 전자 서명을 할 수 있어야 합니다. 두 기기에서 앱을 함께 업데이트하거나 업데이트한 휴대폰에서 Mac용 ZIP을 받으세요. 한국어로 바꾸려면 **Settings → Language → 한국어 → Save**를 선택하세요.

**Homebrew가 있는 노트북** · Wi-Fi를 바꾸기 전에 설치하세요. [Homebrew](https://github.com/2lab-ai/homebrew-tap/blob/master/Formula/zrelay.rb)가 GitHub Releases에서 시스템에 맞는 ZIP을 받아 SHA-256 체크섬을 확인합니다. GitHub 로그인은 필요 없습니다.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

앱을 다시 열 때는 `zrelay`만 실행하세요. 명령줄 도구는 `zrelay-connect`입니다. Windows에서는 WSL 2의 실행 파일 연동을 켜고 WSL 터미널에서 설치하세요. WSL 없이 쓰려면 Windows용 ZIP을 받으세요.

**ZIP으로 설치** · GitHub 릴리스에서 ZIP을 받았다면 3단계로 이동하세요. 전용 Wi-Fi로 [휴대폰에서 직접 받으려면](docs/PROXY-SETUP.ko.md#휴대폰에서-connect-받기) 1단계부터 시작하세요.

1. 휴대폰에서 [공유를 시작](#연결하기)하고 **보기**를 눌러 암호를 확인하세요. 노트북의 네트워크 설정에서 표시된 Wi-Fi에 연결하세요. 휴대폰의 **노트북 접속 주소**를 `http://`와 포트 번호까지 노트북 브라우저에 입력하세요.
2. 안내 페이지의 **이 노트북 IP**와 휴대폰의 승인 요청 IP가 일치하면 휴대폰에서 **웹 승인**을 누르세요. 운영체제와 CPU에 맞는 ZIP을 받으세요.
3. 휴대폰의 **Connect 다운로드 검증**이나 해당 GitHub 릴리스에서 SHA-256을 대조한 뒤 압축을 통째로 푸세요.

| 운영체제 | ZIP에서 열 파일 | 앱 사용 방법 |
|---|---|---|
| macOS 12 이상 | `zRelay.app` | [메뉴 막대 아이콘](docs/CONNECT.md#mac-status-ko)에서 중계 연결, 인터넷, 이 Mac의 Tailscale 상태와 왕복 시간을 확인하세요. 아이콘을 누르면 연결 메뉴와 상세 정보가 나옵니다. |
| Windows 10 버전 2004 이상 | `zRelay.exe` | 최소화하면 알림 영역에 표시됩니다. 아이콘을 클릭해 다시 여세요. `wintun.dll`은 실행 파일과 같은 폴더에 두세요. |
| Linux | `zrelay` | GTK 3.24 이상이 있는 데스크톱에서 실행하세요. [Linux 네트워크 요구 사항](docs/CONNECT.md#수동-연결)을 확인하세요. |

Apple Silicon과 다른 ARM64 기기는 `arm64`, Intel·AMD x64 기기는 `amd64`를 선택하세요. Mac 앱은 임시 서명된 상태로 Apple 공증을 받지 않았습니다. Windows 앱에는 게시자 서명이 없습니다.

## 연결하기

Mac 메뉴를 쓰려면 먼저 앱을 설치하세요. 오프라인에서 앱을 받으려면 1~2단계만 마치고 [ZIP으로 설치](#설치하기)로 돌아가세요.

1. Android 휴대폰에서 모바일 데이터와 Wi-Fi를 켜고 기본 핫스팟을 끄세요. 처음 설치하거나 설정을 초기화하면 **모든 앱**이 켜져 있습니다. 업데이트해도 꺼 둔 설정은 유지됩니다. 노트북 앱을 쓰려면 다시 켜세요. **Wi-Fi 열기**를 누르고 안내를 읽은 뒤 필요한 권한을 허용하세요.
2. Android Wi-Fi 설정이 열리면 현재 네트워크 연결만 해제하세요. Wi-Fi는 켜 둔 채 zRelay로 돌아오면 설정이 이어집니다. **전용 Wi-Fi 연결 가능**이 뜰 때까지 기다리세요.
3. 휴대폰에서 **Mac · Wi-Fi QR 보기**를 누르세요. Mac에서 `zRelay.app`을 열고 메뉴 막대의 **Wi-Fi QR 코드 스캔…**을 선택하세요. 카메라를 허용해 스캔한 뒤 네트워크 이름을 확인하고 **연결**을 누르세요. 이름을 확인할 수 있도록 위치 서비스를 허용하세요. Wi-Fi 암호는 입력할 필요 없습니다. 이미 전용 Wi-Fi에 연결했다면 앱만 여세요.
4. 휴대폰에서 QR 창을 닫고 승인 요청의 Mac 기기 코드와 IP를 Mac 메뉴에 나온 값과 대조하세요. 둘 다 일치할 때만 **한 번 승인**을 누르세요. Connect가 휴대폰의 승인 서명을 확인하면 macOS 권한 창에서 임시 경로와 DNS 변경을 허용하세요. **연결됨 · 모든 앱**이 뜨면 연결된 상태입니다.
5. HTTPS 사이트를 열거나 SSH로 접속해 보세요. 사용하는 동안 Connect를 켜 두세요. 마칠 때는 **연결 해제**로 네트워크 설정을 복원하고 휴대폰에서 **공유 종료**를 누르세요.

**Windows·Linux와 터미널**에서는 [수동으로 연결](docs/CONNECT.md#manual-pairing-ko)하세요. ‘인터넷 없음’이 떠도 Wi-Fi 연결을 유지하세요. 모든 앱을 쓰기 전에 zRelay용으로 바꾼 프록시 설정을 원래대로 돌리세요. 처음 등록할 때 휴대폰의 12자리 코드를 입력하세요. 모든 앱 연결 시 양쪽 화면에서 임시 Connect 기기 코드와 노트북 IP를 대조하고 **한 번 승인**을 누르세요. Mac 로그인 시 자동으로 연결하려면 메뉴 막대 앱의 연결을 해제하고 [`zRelay.command`로 Mac을 등록](docs/CONNECT.md#mac-wi-fi-ko)하세요.

## 다른 휴대폰에서 앱 설치 없이 연결하기

1. 공유하는 휴대폰에서 **Wi-Fi 열기 → 다른 휴대폰 · Wi-Fi QR**을 누르세요. 다른 휴대폰의 카메라로 QR을 스캔하고 연결을 확인하세요. 암호를 입력할 필요가 없습니다.
2. QR은 Wi-Fi 연결 정보만 담고 있습니다. 처음에는 연결한 Wi-Fi의 **프록시 → 수동**에 화면의 서버와 포트를 저장하세요. [PAC 주소로 설정](docs/PROXY-SETUP.ko.md#another-phone-ko)할 수도 있습니다.
3. 웹사이트를 열고 공유하는 휴대폰에서 IP가 일치하는 요청을 **웹 승인**하세요. 필요하면 새로고침하세요. 프록시를 따르는 브라우저와 앱에서 HTTP와 HTTPS를 이용할 수 있습니다.

## Mac에서 Tailscale 사용하기

**모든 앱**으로 연결하면 메뉴 막대에 휴대전화의 서명 응답 시간이 표시됩니다. 다른 기기까지의 지연을 보려면 **Tailscale 기기 선택…**에서 이름을 고르고 **ping 시작**을 누르세요. **네트워크 상세 정보…**에서 최근 10회 ICMP 측정값과 경로, 휴대전화 응답 시간을 비교할 수 있습니다. **기기 ping 중지**를 누르면 선택이 지워집니다.

**네트워크 및 ping 새로 고침**을 누르면 Google과 Cloudflare에 HTTPS 요청을 보냅니다. 앱을 시작할 때 **HTTPS 자동 확인**은 꺼져 있습니다. [상태 기호 읽는 법](docs/CONNECT.md#mac-status-ko)

웹은 열리는데 Homebrew로 설치한 Tailscale이 제어 서버에 연결하지 못하면 **Tailscale 호환 모드**를 사용하세요. 휴대폰에서 **모든 앱**을 켜고, 등록한 휴대폰이 현재 Wi-Fi의 게이트웨이인지 확인하세요.

1. 이미 연결 중이라면 메뉴 막대에서 **연결 해제**를 누르세요. 터미널에서 Connect를 실행했다면 `q`와 Enter로 종료하세요. 자동 설정을 사용 중이면 `zRelay.command`를 열고 **자동 해제**를 선택하세요.
2. 상단 메뉴 막대의 **zRelay → Tailscale 호환 모드**를 켜고 **연결**을 누르세요. 연결 중에는 터널이 IPv4 기본 경로가 됩니다.
3. **연결됨 · 모든 앱**이 뜨면 **Tailscale 제어 경로 검사…**를 누르세요. `SystemDial connected=true`는 제어 서버까지 TCP 연결에 성공했다는 뜻입니다. 이 검사는 Tailscale 계정을 전환하거나 데몬을 재시작하지 않습니다.

로그인 상태는 `tailscale status`로, 다른 기기와의 통신은 [피어 연결 검사](docs/CONNECT.md#ping과-tailscale)로 따로 확인하세요.

## 공유 범위 선택하기

| 방식 | 적용 범위 |
|---|---|
| [모든 앱](docs/CONNECT.md#모든-앱) · 기본값 | 공인 IPv4와 IPv6(`2000::/3`) 목적지의 TCP·UDP 1~65535번 포트와 ICMP Echo를 임시로 휴대폰에 전달합니다. Connect가 Cloudflare DNS(`1.1.1.1`, `1.0.0.1`)를 설정합니다. |
| [웹](docs/PROXY-SETUP.ko.md#pac-주소로-연결하기) | 처음에는 HTTPS 443번과 HTTP 80번이 켜집니다. 일반 HTTP는 설정에서 끌 수 있습니다. PAC, 수동 설정, [전용 브라우저 창](docs/CONNECT.md#전용-브라우저-자동-설정) 중 하나를 쓰세요. |
| [개별 포트](docs/CONNECT.md#포트-전달) | 시스템 경로를 유지하면서 로컬 포트 하나를 공인 TCP·UDP 서비스에 연결하거나 휴대폰에서 ping을 한 번 보냅니다. |

모든 앱 모드는 가상 네트워크 인터페이스를 사용합니다. 자체 경로나 DNS 설정을 쓰는 앱은 다른 경로로 통신할 수 있습니다. zRelay는 VPN 암호화를 추가하지 않습니다. HTTPS, SSH 등 암호화된 통신을 사용하세요.

공인 주소로 ping을 시험하려면 Mac·Linux에서는 `ping -c 3 1.1.1.1`, Windows에서는 `ping -n 3 1.1.1.1`을 실행하세요. 휴대폰이 실제 Echo 응답을 받아야 성공합니다. 원시 IP 패킷 전달과 traceroute는 지원하지 않습니다. [연결 원리와 사용량 집계](docs/HOW-IT-WORKS.ko.md)

[브라우저 시연 영상](docs/zRelay-demo-ko.mp4) · [로그인 시 브라우저 자동 실행](docs/CONNECT.md#로그인할-때-자동-실행하기) · [터미널 사용법](docs/CONNECT.md#수동-연결)

노트북별로 승인하거나 차단하고 IP별 사용량을 확인할 수 있습니다. 시간과 데이터 한도는 공유 세션 전체에 적용됩니다. 연결 대수는 휴대폰과 Wi-Fi 하드웨어에 따라 달라집니다. 요금과 공유 한도는 통신사에서 확인하세요.

**배터리를 아끼려면** 승인 후 안내 탭을 닫고, 사용을 마치면 휴대폰에서 공유를 중지하세요. 대용량 파일을 자주 받는다면 휴대폰에서 [두 중계 방식의 속도를 비교](docs/PERFORMANCE.md#check-your-phone)해 보세요. 공유 데이터 한도를 설정하면 일반 중계 방식으로 동작합니다.

## 연결이 안 될 때

| 증상 | 먼저 확인할 내용 |
|---|---|
| Mac에서 휴대폰을 찾지 못하거나 승인 후 연결이 안 됨 | **자세히 보기…**에서 원인을 읽고 [Mac 연결 문제 해결](docs/CONNECT.md#mac-help-ko)을 따라 하세요. 브라우저로 파일을 받을 때 한 승인만으로는 Mac 터널이 열리지 않습니다. |
| Homebrew에서 `No available formula` 오류가 나거나 `zwallet`을 추천함 | `brew update`로 탭을 갱신한 다음 [설치 명령](docs/CONNECT.md#desktop-apps-ko)을 다시 실행하세요. |
| 승인 후에도 특정 사이트가 안 열림 | 노트북 안내 페이지에서 사이트를 열기 전후의 [요청·연결·응답 수치](docs/CONNECT.md#승인했는데-사이트가-안-열릴-때)를 비교하세요. |
| 폰을 잠그면 Wi-Fi 이름이 사라짐 | **설정 → 화면 잠금 → 연결 기록**을 확인하고 [Wi-Fi 연결과 인터넷 접속을 따로 검사](docs/CONNECT.md#화면-잠금-진단)하세요. |
| 암호가 매번 바뀜 | **설정 → 전용 Wi-Fi → Android 임시 핫스팟 사용**을 끄세요. |
| 대용량 전송이 느림 | **설정 → 프록시 → 이 휴대폰에서 속도 비교**로 [두 전송 방식을 비교](docs/PERFORMANCE.md#check-your-phone)하세요. 모바일 데이터를 쓰지 않습니다. |

## 개발

안드로이드 앱은 Java, C, ARM64 어셈블리로 작성했습니다. 데스크톱 앱은 Go 네트워크 엔진을 공유합니다. 화면은 macOS에서 Swift와 AppKit, Windows에서 Go와 Win32, Linux에서 C와 GTK로 구현했습니다. [Linux 빌드 환경](docs/BUILD.md)에서 `bash scripts/play-host.sh`를 실행하면 앱 서명이나 설치 없이 중계 기능을 테스트할 수 있습니다.

[APK 빌드](docs/BUILD.md) · [Android App Bundle 빌드](docs/PLAY-BUILD.md) · [성능 측정](docs/PERFORMANCE.md) · [관련 프로젝트](docs/ALTERNATIVES.md) · [버그 제보](https://github.com/2lab-ai/zrelay/issues/new)

[기여 안내](CONTRIBUTING.md) · [보안 취약점 제보](SECURITY.md) · [외부 구성 요소](THIRD_PARTY_NOTICES.md) · [개인정보 처리방침](PRIVACY.md)
