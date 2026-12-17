<p align="center"><img src="docs/icon.svg" width="72" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>안드로이드 폰의 인터넷을 노트북 브라우저에서 쓰세요.</strong></p>
<p align="center">
  <a href="README.md">English</a> · 한국어 &nbsp; / &nbsp;
  <a href="#다운로드">다운로드</a> · <a href="docs/CONNECT.md#한국어">연결 가이드</a> · <a href="MANIFESTO.ko.md">선언문</a> · <a href="docs/BUILD.md">빌드</a>
</p>
<p align="center">
  <a href="https://github.com/2lab-ai/zrelay/releases/tag/v0.2.0-preview.10"><img alt="프리뷰 10" src="docs/preview.svg"></a>
  <a href="LICENSE"><img alt="MIT 라이선스" src="docs/mit.svg"></a>
</p>

## GitHub은 폰에서 열리는데, 첨부할 파일은 노트북에 있습니다

사무실 인터넷이 끊겼습니다. GitHub 이슈에 방금 녹화한 버그 영상을 올려야 합니다. 폰 데이터는 무제한인데, 이번 달 핫스팟 한도는 다 썼습니다.

**zRelay를 쓰면 영상을 폰으로 옮길 필요가 없습니다.** 폰이 만든 전용 Wi-Fi에 노트북을 연결하면 Connect가 폰의 프록시를 쓰는 Chrome 또는 Edge 창을 따로 엽니다. 폰에서 노트북을 승인하면 폰이 직접 GitHub에 연결합니다. 그 창에서 이슈를 열고 노트북의 파일을 바로 첨부하세요. HTTPS 암호화는 브라우저부터 GitHub까지 유지됩니다.

여러 앱을 한꺼번에 연결하려면 일반 핫스팟이 간편합니다. 시스템 설정을 그대로 두고 브라우저에서만 작업하고 싶을 때 zRelay를 써 보세요. **공유 데이터 차감 여부는 통신사가 결정합니다.** 사이트가 열려도 어떤 한도에서 차감됐는지는 통신사 사용량 조회에서 확인해야 합니다.

[기기를 고를 권리에 대한 선언문](MANIFESTO.ko.md) · [국내 요금제와 해외 사례](docs/DEVICE-CHOICE.md#선언문을-쓴-이유) · [연결 원리](docs/HOW-IT-WORKS.ko.md)

<p align="center"><a href="https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-ko.mp4"><img src="docs/setup-ko.png" width="100%" alt="휴대폰에서 Wi-Fi를 열고 노트북 브라우저에 표시된 IP를 대조해 승인하는 과정. 클릭하면 44초 시연 영상이 열립니다."></a></p>
<p align="center"><a href="https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-ko.mp4">44초 영상으로 첫 연결 보기</a> · <a href="docs/zRelay-Manifesto.pdf">선언문 읽기 (PDF)</a></p>

## 다운로드

Wi-Fi를 바꾸기 전에 APK와 노트북용 ZIP 하나를 받으세요. [프리뷰 10](https://github.com/2lab-ai/zrelay/releases/tag/v0.2.0-preview.10)을 받으려면 비공개 저장소 접근 권한이 필요합니다. 앱은 회원가입 없이 쓸 수 있습니다.

| 기기 | 다운로드 |
|---|---|
| Android 11 이상 | [zRelay.apk][apk] |
| Apple 실리콘 Mac | [Connect · macOS arm64][mac] |
| Intel Mac | [Connect · macOS amd64][intel] |
| Windows x64 | [Connect · Windows amd64][win] |

프리뷰 4~9를 사용 중이라면 기존 앱 위에 설치하면 설정과 페어링이 유지됩니다. 프리뷰 1~3은 [한 번 재설치](docs/CONNECT.md#이전-버전에서-업데이트)해야 합니다. APK는 서명돼 있습니다. 노트북용 프리뷰에는 Apple 공증과 Windows 게시자 서명이 없습니다. [다운로드 검증 방법](docs/BUILD.md#signing)

## 첫 연결

1. **폰에서 Wi-Fi를 엽니다.** 모바일 데이터, Wi-Fi, 위치를 켜고 기본 핫스팟을 끄세요. 앱에서 **Settings → Language → 한국어 → Save**를 선택하고 **Wi-Fi 열기**를 누르세요. Android 11·12는 정확한 위치, 13 이상은 주변 기기 권한을 허용하세요.
2. **노트북을 연결합니다.** 폰에서 **보기**를 눌러 암호를 확인하고 표시된 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요. Connect 압축을 푼 폴더에서 아래 명령을 실행하고, 처음 한 번은 폰에 표시된 별도의 12자리 코드를 입력하세요.
3. **폰에서 승인합니다.** 새로 열린 브라우저 창의 IP와 폰에 뜬 IP가 같으면 **승인**을 누르세요. Connect를 켜 두고 **그 창에서 새 탭**을 여세요. 연결이 끝나면 전용 창이 닫히고 임시 프로필이 삭제되니 작업을 미리 저장하세요.

| Mac 터미널 | Windows PowerShell |
|---|---|
| `./zRelay-Connect -lang ko` | `.\zRelay-Connect.exe -lang ko` |

**다음부터는** 같은 Wi-Fi 이름과 암호를 씁니다. 페어링 후 Connect 터미널에 `login on`을 입력하고 Enter를 누르면 [다음 로그인부터 자동 실행](docs/CONNECT.md#로그인할-때-자동-실행하기)됩니다. 폰의 Wi-Fi에 다시 연결하면 전용 창이 열립니다. 공유를 새로 시작할 때마다 각 노트북을 승인하세요.

<details>
<summary>자동 연결과 화면 잠금 설정 보기</summary>

<p align="center"><img src="docs/settings-ko.png" width="340" alt="노트북에서 자동 설정, 연결 안내 자동 열기, 잠금 상태에서 공유 유지는 기본으로 켜져 있습니다."></p>

</details>

## 지원 범위

- **웹 브라우저**에서 공개 HTTP(80)와 HTTPS(CONNECT 443)를 지원합니다. 루팅이나 VPN 드라이버, 별도 인증서 설치가 필요 없습니다. 기본 설정에서는 시스템 프록시가 그대로 유지되며 SSH, 게임, 다른 앱은 자동으로 연결되지 않습니다.
- **노트북 여러 대**를 IP별로 승인하고 사용량을 보거나 한 대만 차단할 수 있습니다. 앱에 기기 수 제한은 없으며 실제 연결 대수는 Android와 Wi-Fi 하드웨어에 따라 달라집니다. IP가 재할당될 수 있으니 신뢰하는 사람에게만 암호를 알려 주세요.
- **화면 잠금 중 공유**는 기본으로 켜져 있고 배터리를 더 씁니다. 자동 종료 시간과 데이터 한도를 설정할 수 있습니다. 앱은 프록시가 주고받은 데이터를 합산하므로 통신사 집계와 다를 수 있습니다.

## 대용량 전송

각 방향에서 32 KiB를 넘기면 지원되는 연결은 커널 파이프로 전송합니다. 공유 화면의 **커널 중계**에 이 방식으로 보낸 양이 표시됩니다. **설정 → 프록시 → 이 휴대폰에서 속도 비교**로 [두 방식을 비교](docs/PERFORMANCE.md#preview-7)할 수 있습니다. 모바일 데이터는 쓰지 않습니다. 일반 방식이 빠르면 커널 중계를 끄고 저장하세요. 세션 데이터 한도를 설정한 경우에는 일반 방식을 사용합니다.

## 연결이 안 될 때

| 증상 | 확인할 내용 |
|---|---|
| Wi-Fi에 ‘인터넷 없음’이 뜸 | 연결을 유지하고 Connect 전용 창을 쓰세요. [PAC 또는 수동 프록시 설정](docs/CONNECT.md#직접-연결하거나-설정-복구하기)도 가능합니다. |
| 승인했는데 일부 사이트에서 502 오류가 남 | 새 사이트를 열기 전후로 안내 페이지의 [요청·DNS·TCP·응답 수치](docs/CONNECT.md#승인했는데-사이트가-안-열릴-때)를 비교하세요. |
| 폰을 잠그면 끊김 | **설정 → 화면 잠금 → 연결 기록**에서 끊긴 시각을 확인하세요. [화면 잠금 진단](docs/CONNECT.md#화면-잠금-진단)으로 시작할 때와 2분, 30분 뒤에 Wi-Fi와 HTTPS를 따로 확인하세요. |
| 암호가 매번 바뀜 | [설정 → 전용 Wi-Fi](docs/CONNECT.md#암호와-화면-잠금)에서 **Android 임시 핫스팟 사용**을 끄세요. |

## 개발

[안드로이드 앱](app/src/main/java/ai/twolab/relay)은 Java와 [C·ARM64 어셈블리](app/src/main/cpp)로, [Connect](desktop)는 Go 표준 라이브러리로 만들었습니다. [Linux 빌드 환경](docs/BUILD.md)을 준비한 뒤 두 스크립트로 테스트와 패키징을 실행하세요.

```sh
bash scripts/build.sh
bash scripts/desktop.sh
```

첫 TCP 연결이 225ms 안에 성사되지 않으면 [IPv4와 IPv6 중 다른 쪽도 시도](docs/PERFORMANCE.md#preview-6--2026-12-18)할 수 있습니다. 요청 데이터는 먼저 연결된 쪽으로만 보냅니다.

[빌드 및 테스트 결과](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml) · [성능 측정](docs/PERFORMANCE.md) · [관련 프로젝트](docs/ALTERNATIVES.md) · [MIT 라이선스](LICENSE)

[버그를 제보할 때](https://github.com/2lab-ai/zrelay/issues/new)는 버전, 기기, 운영체제와 처음 실패한 단계를 알려 주세요. 페어링 코드, IP, 암호, 방문 기록은 제외하세요.

[apk]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay.apk
[mac]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay-Connect-macos-arm64.zip
[intel]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay-Connect-macos-amd64.zip
[win]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay-Connect-windows-amd64.zip
