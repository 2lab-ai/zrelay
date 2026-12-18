<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>안드로이드 폰의 인터넷을 노트북 브라우저에서 쓰세요.</strong></p>
<p align="center">
  <a href="README.md">English</a> · 한국어 &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases">다운로드</a> ·
  <a href="docs/CONNECT.md#한국어">연결 가이드</a> · <a href="MANIFESTO.ko.md">선언문</a> · <a href="LICENSE">MIT</a>
</p>

GitHub에 버그를 제보하던 중 사무실 인터넷이 끊겼습니다. 첨부할 영상은 노트북에 있고, GitHub는 휴대폰에서만 열립니다.

**영상을 휴대폰으로 옮길 필요가 없습니다.** zRelay가 휴대폰에서 전용 Wi-Fi를 열고 웹 프록시를 실행합니다. 휴대폰에서 노트북을 승인하면 노트북 브라우저로 영상을 바로 올릴 수 있습니다. 브라우저와 GitHub 사이의 HTTPS 암호화도 유지됩니다.

![노트북이 전용 Wi-Fi로 HTTPS 연결을 요청하면 휴대폰이 승인 여부를 확인하고 웹사이트에 연결합니다.](docs/route.ko.svg)

## 연결하기

Wi-Fi를 바꾸기 전에 [릴리스](https://github.com/2lab-ai/zrelay/releases)에서 `zRelay.apk`를 받으세요. 인터넷에 연결된 Android 11 이상 휴대폰과 웹 프록시를 지원하는 브라우저가 필요합니다. 계정 가입, 루팅, 인증서 설치는 필요 없습니다.

한국어로 보려면 **Settings → Language → 한국어 → Save**를 선택하세요.

1. **휴대폰에서 공유를 시작합니다.** Wi-Fi와 모바일 데이터를 켜고 기본 핫스팟은 끄세요. **Wi-Fi 열기**를 누른 뒤 공유 안내를 읽고 Wi-Fi 연결에 필요한 권한을 허용하세요.
2. **노트북을 연결합니다.** 폰에서 **보기**를 눌러 암호를 확인하세요. 노트북에 ‘인터넷 없음’이 떠도 연결을 유지하고 폰에 표시된 `http://` 주소 전체를 브라우저에 입력하세요.
3. **노트북을 승인합니다.** 두 화면에 표시된 노트북 IP가 일치하면 폰에서 **승인**을 누르세요. IP는 다른 기기에 재할당될 수 있으니 신뢰하는 기기만 승인하세요.
4. **프록시를 설정합니다.** 원래 설정을 기록해 두세요. 노트북의 자동 프록시 구성에 안내 페이지의 PAC 주소를 붙여 넣거나, HTTPS 프록시에 폰의 IP와 포트를 입력하세요. 새 탭에서 HTTPS 사이트를 열어 연결을 확인하세요.

사용을 마치면 폰에서 **공유 종료**를 누르고 노트북의 프록시 설정을 원래대로 돌리세요.

### 브라우저 창 하나에만 적용하려면

[zRelay Connect](docs/CONNECT.md#전용-브라우저-자동-설정)는 프록시를 설정한 Chrome 또는 Edge 창을 따로 엽니다. Mac이나 Windows용 Connect를 받으세요. 공유를 시작하기 전에 폰에서 **설정 → 자동 연결 → 노트북에서 자동 설정**을 켜고 노트북에서 Connect를 실행하세요. 처음 한 번만 페어링 코드를 입력합니다. 연결이 끝나면 전용 창도 닫히므로 먼저 작업을 저장하세요.

[Connect 시연 영상](https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-ko.mp4) · [로그인할 때 자동 실행하기](docs/CONNECT.md#로그인할-때-자동-실행하기)

## 공유 범위

- **웹 접속**은 기본으로 HTTPS 443 포트를 사용합니다. 일반 HTTP 80 포트는 설정에서 켤 수 있고, 내용이 암호화되지 않습니다. 프록시 설정을 무시하는 앱이나 UDP를 쓰는 게임은 연결되지 않을 수 있습니다.
- **기기 승인**에서 노트북별로 승인과 차단을 결정하고 IP별 사용량을 확인할 수 있습니다. 시간과 데이터 한도는 전체 기기에 함께 적용됩니다. 실제 연결 대수는 휴대폰과 Wi-Fi 하드웨어에 따라 달라집니다.
- **사용량**은 앱이 중계한 데이터의 합계입니다. 요금과 공유 한도 차감은 통신사에서 확인하세요. [연결 원리와 사용량 집계](docs/HOW-IT-WORKS.ko.md)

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
