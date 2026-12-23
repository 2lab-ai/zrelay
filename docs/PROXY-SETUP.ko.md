# 다른 휴대폰 연결과 노트북 오프라인 설정

[English](PROXY-SETUP.md) · [Connect 받기](#휴대폰에서-connect-받기) · [PAC 주소 사용](#pac-주소로-연결하기) · [연결 상태 점검](CONNECT.md#승인했는데-사이트가-안-열릴-때)

다른 휴대폰은 앱이나 프로필, 인증서 없이 zRelay로 웹을 씁니다. 공유하는 휴대폰의 코드에 Wi-Fi 암호가 들어 있으니 신뢰하는 사람에게만 보여 주세요.

<a id="another-phone-ko"></a>

## 다른 휴대폰 연결하기

1. 공유하는 휴대폰에서 **공유 시작**을 누르고 **기기 추가**에서 **다른 휴대폰**을 누르세요. 그 화면이 두 휴대폰의 순서를 안내합니다.
2. 다른 휴대폰의 카메라로 코드를 스캔하고 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요.
3. 처음 한 번 프록시를 직접 설정하세요. 코드는 Wi-Fi 연결까지만 하고 프록시는 설정하지 못합니다. 다른 휴대폰의 Wi-Fi 설정에서 이 네트워크를 열고 프록시를 ‘수동’으로 바꾼 뒤, 공유하는 휴대폰에 나온 두 값을 입력하세요. 같은 화면의 두 번째 코드를 스캔하면 복사 버튼이 있는 페이지가 열립니다. 자동 구성을 고를 수 있으면 두 값 대신 주소 하나(PAC)만 넣어도 됩니다.
4. 다른 휴대폰에서 웹사이트를 여세요. 공유하는 휴대폰에 나온 IP가 다른 휴대폰의 Wi-Fi IP와 같을 때만 **웹 승인**을 누르세요. 사이트에 오류가 보이면 다시 여세요.
5. 다 쓰면 공유를 종료하거나 기기를 차단하고, 프록시를 ‘없음’으로 되돌리세요. 프록시 값은 그 Wi-Fi에 저장됩니다. 다음에 쓸 때는 공유하는 휴대폰의 값과 같은지 확인하세요.

연결 경로를 확인하려면 다른 휴대폰의 모바일 데이터를 잠깐 끄고 새 HTTPS 사이트를 연 뒤 페이지에 **웹 연결됨**이 나오는지 보세요.

두 번째 코드의 페이지는 주소가 `/guest`로 끝납니다. 그 휴대폰에서 다음에 할 일을 알려 주며 승인 전에도 열립니다. 요청이 만료되면 **다시 요청**을 누르세요. 차단됐다면 공유하는 휴대폰에서 그 기기를 누르고 **차단 해제**한 뒤 새 요청을 승인하세요.

**웹 승인**은 프록시를 따르는 앱에 공인 주소의 HTTP 80번과 HTTPS CONNECT 443번을 허용합니다. 처음에는 둘 다 켜져 있고 저장한 설정은 유지됩니다. 일반 HTTP는 통신 내용이 노출될 수 있습니다. 이 승인으로는 Connect 터널이나 다른 포트, UDP, ping을 쓸 수 없습니다.

## 휴대폰에서 Connect 받기

1. 휴대폰에서 [공유를 시작](CONNECT.md#첫-연결)하고 **노트북 → 노트북에 zRelay 설치**를 누르세요. Wi-Fi 암호와 노트북에서 열 주소가 나옵니다.
2. 노트북을 그 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요. **노트북 접속 주소**를 `http://`와 포트까지 브라우저에 입력하세요.
3. 두 화면의 IP가 같으면 휴대폰에서 **웹 승인**을 누르세요. 승인된 노트북만 파일을 받을 수 있습니다. 신뢰하는 기기만 승인하세요.
4. 이 노트북에 맞는 다운로드 버튼을 누르세요. 프로세서가 다르면 **다른 연결 방법**에서 맞는 ZIP을 고르세요. Mac의 프로세서는 **이 Mac에 관하여**에 나옵니다.

| 노트북 | 선택할 ZIP | 압축을 푼 폴더에서 실행하는 방법 |
|---|---|---|
| Mac | Apple Silicon은 `macos-arm64`, Intel은 `macos-amd64` | 메뉴 막대 앱 `zRelay.app` |
| Windows | x64는 `windows-amd64`, Arm은 `windows-arm64` | `zRelay.exe` |
| Linux | x86_64는 `linux-amd64`, aarch64는 `linux-arm64` | `zrelay` |

휴대폰에 ZIP 6개가 모두 들어 있어 노트북에 인터넷이 없어도 받을 수 있습니다. 다운로드 항목이 없거나 다운로드가 차단되면 [PAC 주소](#pac-주소로-연결하기)를 사용하세요. 인터넷 연결 후 [릴리스](https://github.com/2lab-ai/zrelay/releases)에서도 Connect를 받을 수 있습니다.

**실행 전**에 [ZIP의 SHA-256을 확인](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing)하고 휴대폰의 **Connect 다운로드 검증**에서 같은 파일을 선택해 대조하세요. 별도로 확인한 해당 릴리스의 해시도 쓸 수 있습니다. Mac에서는 `shasum -a 256`, PowerShell에서는 `Get-FileHash -Algorithm SHA256`, Linux에서는 `sha256sum` 뒤에 ZIP 파일 이름을 입력하세요. 같은 로컬 HTTP 페이지에서 받은 해시는 파일 손상을 확인하는 데 쓸 수 있지만, 파일의 출처까지 검증하지는 못합니다. 운영체제가 실행을 차단하면 보안 설정을 유지하고 PAC로 연결하세요.

## 처음 한 번 휴대폰 등록하기

zRelay용으로 바꾼 프록시나 PAC 설정을 원래대로 돌리세요. ZIP 폴더 전체의 압축을 풀고 Connect는 한 번에 하나만 실행하세요. 파일을 받을 때 누른 **웹 승인**은 Connect 연결을 승인하지 않습니다.

- **Mac 메뉴** · `zRelay.app`을 열고 [Mac을 승인](CONNECT.md#approve-mac-ko)하세요.
- **Windows·Linux와 터미널** · 처음에 [휴대폰 코드 12자리](CONNECT.md#manual-pairing-ko)를 입력하세요. 운영체제별 준비물은 [준비 사항](CONNECT.md#수동-연결)에 있습니다.
- **Mac 로그인 시 자동 연결** · `zRelay.command`에서 [**자동 설정**](CONNECT.md#mac-wi-fi-ko)을 선택해 Mac을 등록하세요.
- **[전용 브라우저](CONNECT.md#전용-브라우저-자동-설정)** · Connect가 Chrome이나 Edge 창을 따로 엽니다. Linux에서는 Chromium도 됩니다. 연결이 끝나면 창이 닫히므로 작업을 먼저 저장하세요. Mac과 Windows에서는 [로그인할 때 자동 실행](CONNECT.md#로그인할-때-자동-실행하기)도 됩니다.

사용 중에는 Connect를 켜 두세요. 관리자 권한을 한 번 허용하면 모든 앱 연결은 해제할 때까지 자동으로 이어집니다. 터미널에서 바로 다시 시도하려면 `r`과 Enter, 종료하려면 `q`와 Enter를 누르세요. 한국어 안내를 보려면 명령에 `-lang ko`를 붙이세요. 휴대폰을 찾지 못하면 실행 명령 뒤에 `-host`와 휴대폰의 사설 IPv4 주소를 붙이세요.

## PAC 주소로 연결하기

시스템 프록시를 따르는 브라우저를 사용한다면 안내 페이지에서 `/proxy.pac`로 끝나는 주소 전체를 복사하세요. 페이지에 앱 다운로드가 먼저 나오면 주소는 **다른 연결 방법** 안에 있습니다. Connect를 설치하거나 자동 검색을 켤 필요가 없습니다. 원래 설정을 기록하고 한 가지 방법만 사용하세요. 다른 네트워크로 옮길 때는 원래 설정으로 복원하세요.

| 운영체제 | 주소를 붙여 넣을 위치 |
|---|---|
| [macOS](https://support.apple.com/ko-kr/guide/mac-help/mchlp25912/27/mac/27) | 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → **자동 프록시 구성** |
| [Windows](https://support.microsoft.com/ko-kr/windows/experience/connectivity-networking/use-a-proxy-server-in-windows) | 설정 → 네트워크 및 인터넷 → 프록시 → **설정 스크립트 사용** → 설정 |
| [GNOME](https://help.gnome.org/gnome-help/net-proxy.html) | 네트워크 → 네트워크 프록시 → **자동** |

새 HTTPS 사이트를 열어 보세요. 접속이 안 되면 안내 페이지를 보세요. 아직 프록시를 설정하라고 나오면 요청이 휴대폰에 도착하지 않은 것입니다. **연결 기록**은 실패한 뒤에 나타나며 요청 수를 보여 줍니다. 외부 인터넷에 연결되지 않아도 로컬 안내 페이지는 열립니다.

## Mac의 자동 프록시 인식 스위치는 어떻게 작동하나요?

**Wi-Fi에 접속할 때 macOS 권한 창을 띄우려면 [Connect 자동 설정](CONNECT.md#mac-wi-fi-ko)을 사용하세요.** Mac의 **자동 프록시 인식**은 네트워크에서 프록시 설정 파일의 주소만 찾습니다. 이 스위치만으로는 모든 앱을 시작하거나 ping과 Tailscale을 연결할 수 없습니다. [WPAD](https://learn.microsoft.com/en-us/windows/win32/winhttp/winhttp-autoproxy-support)는 보통 DHCP나 DNS를 이용합니다. zRelay는 Android의 [Wi-Fi Direct](https://developer.android.com/reference/android/net/wifi/p2p/WifiP2pConfig.Builder) DHCP·DNS 설정을 변경하지 않으므로 이 스위치만 켜면 주소를 찾지 못할 수 있습니다.

zRelay는 화면에 표시된 프록시 포트의 `/proxy.pac`와 `/wpad.dat`에서 같은 설정 파일을 제공합니다. 자동 검색을 켜면 휴대폰의 전용 Wi-Fi 주소에서 80번 포트로도 `/wpad.dat` 제공을 시도합니다. 결과는 휴대폰의 **Wi-Fi 암호와 주소 → 이번 공유**에 나옵니다. **80번 포트를 사용할 수 없어도 Connect 또는 PAC 주소로 연결할 수 있습니다.** 외부 웹 요청을 전달하려면 휴대폰에서 노트북을 승인해야 합니다.
