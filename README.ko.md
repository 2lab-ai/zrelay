<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>안드로이드 폰의 인터넷을 노트북에서 쓰세요.</strong></p>
<p align="center">
  <a href="README.md">English</a> · 한국어 &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases">다운로드</a> ·
  <a href="docs/CONNECT.md#한국어">연결 가이드</a> · <a href="MANIFESTO.ko.md">선언문</a> · <a href="LICENSE">MIT</a>
</p>

GitHub에 버그를 제보하던 중 사무실 인터넷이 끊겼습니다. 첨부할 영상은 노트북에 있고, GitHub는 휴대폰에서만 열립니다.

**영상을 휴대폰으로 옮길 필요가 없습니다.** zRelay가 휴대폰에서 전용 Wi-Fi를 열고 웹 프록시를 실행합니다. 휴대폰에서 노트북을 승인하면 노트북 브라우저로 영상을 바로 올릴 수 있습니다. 브라우저와 GitHub 사이의 HTTPS 암호화도 유지됩니다.

![노트북이 전용 Wi-Fi로 HTTPS 연결을 요청하면 휴대폰이 승인 여부를 확인하고 웹사이트에 연결합니다.](docs/route.ko.svg)

Git을 SSH로 쓰거나 웹 프록시를 따르지 않는 앱이 필요하다면 [전체 터널](docs/CONNECT.md#전체-터널)을 선택하세요. 공개 인터넷의 TCP·UDP와 DNS 요청을 휴대폰으로 보냅니다. 노트북 관리자 권한이 필요합니다. 웹만 쓴다면 아래 기본 설정으로 시작하세요.

## 웹 연결하기

인터넷에 연결된 Android 11 이상 휴대폰에 [zRelay.apk](https://github.com/2lab-ai/zrelay/releases)를 설치하세요. **노트북에서 인터넷이 안 돼도 휴대폰에서 Connect를 바로 받을 수 있습니다.** 기본 웹 모드에는 계정 가입, 관리자 권한, 인증서 설치가 필요 없습니다.

한국어로 보려면 **Settings → Language → 한국어 → Save**를 선택하세요.

1. **Wi-Fi를 여세요.** 휴대폰의 Wi-Fi와 모바일 데이터를 켜고 기본 핫스팟은 끄세요. 자동 설정을 쓰려면 **설정 → 자동 연결**에서 **프록시 자동 검색**과 **연결 안내 자동 열기**를 켜고 저장하세요. **Wi-Fi 열기**를 누른 뒤 공유 안내를 읽고 Wi-Fi 권한을 허용하세요.
2. **노트북을 연결하세요.** 폰에서 **보기**를 눌러 암호를 확인하세요. ‘인터넷 없음’이 떠도 연결을 유지하고 폰에 표시된 `http://` 주소를 포트 번호까지 브라우저에 입력하세요.
3. **노트북을 승인하세요.** 두 화면에 표시된 노트북 IP가 일치하면 폰에서 **승인**을 누르세요. IP는 다른 기기에 재할당될 수 있으니 신뢰하는 기기만 승인하세요.
4. **연결 방법을 선택하세요.** 아래 두 가지 중 하나를 설정하고 새 HTTPS 사이트를 열어 보세요.

| 방법 | 사용법 |
|---|---|
| [zRelay Connect](docs/PROXY-SETUP.ko.md) | 안내 페이지에서 추천 운영체제를 확인하고 프로세서를 선택하세요. ZIP을 검증하고 압축을 푼 뒤 Connect를 실행하세요. 처음 한 번 폰의 연결 코드를 입력하고 Connect를 켜 두세요. |
| [PAC 주소](docs/PROXY-SETUP.ko.md#pac-주소로-연결하기) | 원래 프록시 설정을 기록한 뒤 자동 프록시 구성에 안내 페이지의 PAC 주소를 붙여 넣으세요. Connect를 설치하거나 자동 검색을 켤 필요가 없습니다. |

Connect가 전용 Wi-Fi에서 등록한 휴대폰을 찾아 macOS, Windows, Linux에서 Chrome 또는 Edge 창을 따로 엽니다. Linux에서는 Chromium도 지원합니다. 프록시는 이 창에만 적용됩니다. Mac의 **자동 프록시 인식** 스위치만 켜면 [휴대폰을 찾지 못할 수 있습니다](docs/PROXY-SETUP.ko.md#mac의-자동-프록시-인식-스위치는-어떻게-작동하나요).

**공유 종료**를 누르면 Connect 전용 창도 닫히므로 먼저 작업을 저장하세요. PAC를 썼다면 노트북의 프록시 설정을 원래대로 돌리세요.

[Connect 시연 영상](https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-ko.mp4) · [로그인할 때 자동 실행하기](docs/CONNECT.md#로그인할-때-자동-실행하기)

## 전체 터널

휴대폰에서 **설정 → 프록시 → 전체 터널**을 켜고 저장한 뒤 공유를 다시 시작하세요. 자동 검색도 함께 켜집니다. 노트북에서 [Connect 파일과 실행 환경을 확인](docs/CONNECT.md#전체-터널)한 뒤 관리자 권한으로 `-full` 옵션을 사용하세요. Windows에는 별도로 Wintun 드라이버 라이브러리가 필요합니다.

승인된 노트북은 SSH 22번을 비롯한 공개 인터넷의 TCP·UDP 포트에 연결할 수 있습니다. 기본 DNS는 `1.1.1.1`입니다. IPv4 핑은 휴대폰과 목적지가 허용할 때 작동합니다. 전용 Wi-Fi 구간에 VPN 암호화가 추가되지는 않습니다. 민감한 통신에는 HTTPS나 SSH를 사용하세요. `q`와 Enter 또는 Ctrl+C로 종료하면 노트북 설정을 복원합니다.

## 공유 범위

- **웹 모드**는 기본으로 HTTPS 443번 포트를 사용합니다. 일반 HTTP 80번 포트는 설정에서 켤 수 있으며 내용이 암호화되지 않습니다. 웹용 HTTP 스위치를 꺼도 전체 터널의 TCP 80번 연결은 차단되지 않습니다.
- **기기 승인**에서 노트북별로 승인과 차단을 결정하고 IP별 사용량을 확인할 수 있습니다. 시간과 데이터 한도는 전체 기기에 함께 적용됩니다. 실제 연결 대수는 휴대폰과 Wi-Fi 하드웨어에 따라 달라집니다.
- **사용량**은 앱이 중계한 데이터의 합계입니다. 요금과 공유 한도 차감은 통신사에서 확인하세요. [연결 원리와 사용량 집계](docs/HOW-IT-WORKS.ko.md)

## 연결이 안 될 때

| 증상 | 먼저 확인할 내용 |
|---|---|
| 앱이 프록시 설정을 무시함 | [전체 터널 조건](docs/CONNECT.md#전체-터널)을 확인하세요. 외부에서 들어오는 포트 포워딩과 사설망 목적지는 지원하지 않습니다. |
| 승인 후에도 특정 사이트가 안 열림 | 노트북 안내 페이지에서 사이트를 열기 전후의 [요청·연결·응답 수치](docs/CONNECT.md#승인했는데-사이트가-안-열릴-때)를 비교하세요. |
| 폰을 잠그면 Wi-Fi 이름이 사라짐 | **설정 → 화면 잠금 → 연결 기록**을 확인하고 [Wi-Fi 연결과 인터넷 접속을 따로 검사](docs/CONNECT.md#화면-잠금-진단)하세요. |
| 암호가 매번 바뀜 | **설정 → 전용 Wi-Fi → Android 임시 핫스팟 사용**을 끄세요. |
| 대용량 전송이 느림 | **설정 → 프록시 → 이 휴대폰에서 속도 비교**로 [두 전송 방식을 비교](docs/PERFORMANCE.md#check-your-phone)하세요. 모바일 데이터를 쓰지 않습니다. |

## 개발

안드로이드 앱은 Java, C, ARM64 어셈블리로, 노트북 도구는 Go로 작성했습니다. [Linux 빌드 환경](docs/BUILD.md)에서 `bash scripts/play-host.sh`를 실행하면 앱 서명이나 설치 없이 중계 기능을 테스트할 수 있습니다.

[APK 빌드](docs/BUILD.md) · [Android App Bundle 빌드](docs/PLAY-BUILD.md) · [성능 측정](docs/PERFORMANCE.md) · [관련 프로젝트](docs/ALTERNATIVES.md) · [버그 제보](https://github.com/2lab-ai/zrelay/issues/new)

[기여 안내](CONTRIBUTING.md) · [보안 취약점 제보](SECURITY.md) · [외부 구성 요소](THIRD_PARTY_NOTICES.md) · [개인정보 처리방침](PRIVACY.md)
