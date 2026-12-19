<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>안드로이드 폰의 인터넷을 노트북 앱에서 쓰세요.</strong></p>
<p align="center">
  <a href="README.md">English</a> · 한국어 &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases">다운로드</a> ·
  <a href="docs/CONNECT.md#한국어">연결 가이드</a> · <a href="MANIFESTO.ko.md">선언문</a> · <a href="LICENSE">MIT</a>
</p>

사무실 인터넷이 끊겨도 노트북에서 SSH와 브라우저, 화상 회의를 계속 써야 할 때가 있습니다. **모든 앱**을 켜면 zRelay Connect가 공인 주소로 향하는 TCP·UDP와 ping을 휴대폰으로 보냅니다. 앱마다 프록시를 설정하거나 포트를 하나씩 지정할 필요가 없습니다.

## 연결하기

인터넷에 연결된 Android 11 이상 휴대폰에 [zRelay.apk](https://github.com/2lab-ai/zrelay/releases)를 설치하세요. 노트북이 오프라인이어도 전용 Wi-Fi로 휴대폰에서 Connect를 받을 수 있습니다. 계정 가입, 안드로이드 루팅, 인증서 설치는 필요 없습니다.

한국어로 보려면 **Settings → Language → 한국어 → Save**를 선택하세요.

1. **휴대폰에서 공유를 시작하세요.** Wi-Fi와 모바일 데이터를 켜고 기본 핫스팟을 끄세요. zRelay 첫 화면에서 **모든 앱**을 켠 뒤 **Wi-Fi 열기**를 누르세요. 공유 안내를 읽고 Wi-Fi 권한을 허용하세요.
2. **노트북을 연결하세요.** zRelay용으로 바꾼 프록시나 PAC 설정을 먼저 원래대로 돌리세요. 휴대폰에서 **보기**를 눌러 암호를 확인하고 표시된 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하고 폰에 표시된 `http://` 주소를 포트 번호까지 브라우저에 입력하세요.
3. **노트북을 승인하세요.** 두 화면의 노트북 IP가 같으면 폰에서 **승인**을 누르세요. IP는 다른 기기에 재할당될 수 있으니 신뢰하는 기기만 승인하세요.
4. **Connect를 받으세요.** 안내 페이지에서 [ZIP을 받아](docs/PROXY-SETUP.ko.md) 폰의 **Connect 다운로드 검증** 화면에서 SHA-256을 대조하세요. 계속 쓸 로컬 폴더에 압축을 푸세요. Mac에서는 `~/Applications`를 권장합니다.

**데스크톱 앱**을 사용하려면 Mac에서 `zRelay.app`, Windows에서 `zRelay.exe`, Linux에서 `zrelay`를 실행하고 **연결**을 누르세요. Mac에서는 상단 메뉴 막대의 **zRelay**를 클릭합니다. 필요하면 연결 전에 **Tailscale 호환 모드**를 켜세요. [Homebrew 설치](docs/CONNECT.md#desktop-apps-ko)는 `brew install 2lab-ai/tap/zrelay`, 실행은 `zrelay`입니다.

**[Mac에서 자동 설정하기](docs/CONNECT.md#mac-wi-fi-ko)** — `zRelay.command`를 열고 **자동 설정**을 선택하세요. 처음 한 번 폰의 12자리 연결 코드를 입력하세요. 폰에서 **이 Mac 기억**을 누르고 Mac의 IP와 기기 코드가 두 화면에서 모두 일치할 때만 **기억하고 승인**을 누르세요.

다음부터 **모든 앱**을 켠 폰의 Wi-Fi에 접속하면 Connect가 등록한 폰의 서명을 확인하고 폰이 Mac을 확인합니다. macOS 관리자 권한 창에서 Touch ID가 표시되면 지문으로, 그 외에는 관리자 암호로 승인하세요. 웹페이지에는 관리자 암호를 입력하지 마세요.

**모든 운영체제에서 수동으로 연결하기** — Mac에서 **이번만**을 선택하거나 운영체제별 [실행 파일을 옵션 없이 실행](docs/CONNECT.md#수동-연결)하세요. 처음 한 번 페어링하고 공유를 시작할 때마다 폰에서 노트북 IP를 승인하세요. 연결할 때마다 관리자 권한을 허용하고 Connect를 켜 두세요.

새 웹사이트를 열거나 평소 쓰던 SSH로 연결해 보세요. 자동 설정을 쓴다면 `zRelay.command`를 다시 열어 재연결하거나 자동 설정을 해제할 수 있습니다. 터미널에서는 `r`과 Enter로 재시도하고 `q`와 Enter로 종료하세요. 공유를 마치려면 폰에서 **공유 종료**를 누르세요.

[운영체제별 준비물](docs/CONNECT.md#모든-앱) · [ping과 Tailscale 확인](docs/CONNECT.md#ping과-tailscale) · [브라우저 시연 영상](https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-ko.mp4) · [로그인 시 브라우저 자동 실행](docs/CONNECT.md#로그인할-때-자동-실행하기)

## 공유 범위 선택하기

| 방식 | 적용 범위 |
|---|---|
| [모든 앱](docs/CONNECT.md#모든-앱) | 공인 IPv4와 IPv6(`2000::/3`) 목적지의 TCP·UDP 1~65535번 포트와 ICMP Echo를 임시로 휴대폰에 전달합니다. Connect가 Cloudflare DNS(`1.1.1.1`, `1.0.0.1`)를 설정합니다. |
| [웹](docs/PROXY-SETUP.ko.md#pac-주소로-연결하기) · 기본값 | HTTPS 443번을 사용하고 일반 HTTP 80번은 선택 사항입니다. PAC, 수동 설정, [전용 브라우저 창](docs/CONNECT.md#전용-브라우저-자동-설정) 중 하나를 쓰세요. |
| [개별 포트](docs/CONNECT.md#포트-전달) | 시스템 경로를 유지하면서 로컬 포트 하나를 공인 TCP·UDP 서비스에 연결하거나 휴대폰에서 ping을 한 번 보냅니다. |

모든 앱 모드는 가상 네트워크 인터페이스를 사용하며 VPN 암호화를 추가하지 않습니다. HTTPS, SSH 등 암호화된 통신을 사용하세요. ping은 실제 Echo 응답이 있어야 성공합니다. 원시 IP 패킷 전달과 traceroute는 지원하지 않습니다. [연결 원리와 사용량 집계](docs/HOW-IT-WORKS.ko.md)

노트북별로 승인하거나 차단하고 IP별 사용량을 확인할 수 있습니다. 시간과 데이터 한도는 공유 세션 전체에 적용됩니다. 연결 대수는 휴대폰과 Wi-Fi 하드웨어에 따라 달라집니다. 요금과 공유 한도는 통신사에서 확인하세요.

## 연결이 안 될 때

| 증상 | 먼저 확인할 내용 |
|---|---|
| 승인 후에도 특정 사이트가 안 열림 | 노트북 안내 페이지에서 사이트를 열기 전후의 [요청·연결·응답 수치](docs/CONNECT.md#승인했는데-사이트가-안-열릴-때)를 비교하세요. |
| 폰을 잠그면 Wi-Fi 이름이 사라짐 | **설정 → 화면 잠금 → 연결 기록**을 확인하고 [Wi-Fi 연결과 인터넷 접속을 따로 검사](docs/CONNECT.md#화면-잠금-진단)하세요. |
| 암호가 매번 바뀜 | **설정 → 전용 Wi-Fi → Android 임시 핫스팟 사용**을 끄세요. |
| 대용량 전송이 느림 | **설정 → 프록시 → 이 휴대폰에서 속도 비교**로 [두 전송 방식을 비교](docs/PERFORMANCE.md#check-your-phone)하세요. 모바일 데이터를 쓰지 않습니다. |

## 개발

안드로이드 앱은 Java, C, ARM64 어셈블리로, 노트북 도구는 Go로 작성했습니다. [Linux 빌드 환경](docs/BUILD.md)에서 `bash scripts/play-host.sh`를 실행하면 앱 서명이나 설치 없이 중계 기능을 테스트할 수 있습니다.

[APK 빌드](docs/BUILD.md) · [Android App Bundle 빌드](docs/PLAY-BUILD.md) · [성능 측정](docs/PERFORMANCE.md) · [관련 프로젝트](docs/ALTERNATIVES.md) · [버그 제보](https://github.com/2lab-ai/zrelay/issues/new)

[기여 안내](CONTRIBUTING.md) · [보안 취약점 제보](SECURITY.md) · [외부 구성 요소](THIRD_PARTY_NOTICES.md) · [개인정보 처리방침](PRIVACY.md)
