# 다른 휴대폰 연결과 노트북 오프라인 설정

[English](PROXY-SETUP.md) · [Connect 받기](#휴대폰에서-connect-받기) · [PAC 주소 사용](#pac-주소로-연결하기) · [연결 상태 점검](CONNECT.md#승인했는데-사이트가-안-열릴-때)

다른 휴대폰에 앱이나 프로필, 인증서를 설치할 필요가 없습니다. Wi-Fi 암호가 QR에 포함되므로 신뢰하는 사람에게만 보여 주세요.

<a id="another-phone-ko"></a>

## 다른 휴대폰 연결하기

1. 공유하는 휴대폰에서 **Wi-Fi 열기 → 다른 휴대폰 · Wi-Fi QR**을 누르세요. 노트북에서도 Connect를 사용 중이라면 **모든 앱**을 그대로 켜 두세요.
2. 다른 휴대폰의 카메라로 QR을 스캔하고 Wi-Fi 연결을 확인하세요. ‘인터넷 없음’이 떠도 전용 Wi-Fi 연결을 유지하세요.
3. QR에는 Wi-Fi 연결 정보만 들어 있습니다. 처음에는 연결한 Wi-Fi의 세부 설정에서 **프록시 → 수동**을 선택하세요. 서버에는 화면의 IP만 입력하고 포트는 별도 칸에 입력한 뒤 저장하세요. iPhone에서는 **설정 → Wi-Fi → ⓘ → 프록시 구성 → 수동**을 여세요. 자동 구성을 지원하면 PAC 주소를 붙여넣어도 됩니다. 원래 설정은 기록해 두세요.
4. 웹사이트를 여세요. 공유하는 휴대폰에 표시된 IP가 다른 휴대폰의 Wi-Fi IP와 일치할 때만 **웹 승인**을 누르세요. 필요하면 새로고침하세요. 별도로 안내 페이지를 열 필요는 없습니다.
5. 연결 경로를 확인하려면 다른 휴대폰의 모바일 데이터를 잠깐 끄고 새 HTTPS 사이트를 여세요. 응답 수가 늘었는지 확인한 뒤 모바일 데이터를 복원하세요. 사용을 마치면 기기를 차단하거나 공유를 종료하고 바꾼 프록시 설정을 원래대로 되돌리세요.

`/guest`로 끝나는 주소를 열면 승인 전에도 내 IP와 승인 상태가 보이고 프록시 서버와 PAC 주소를 복사할 수 있습니다. 이 페이지는 전용망에서 열리므로 외부 접속은 따로 확인하세요. 요청이 만료되면 새로고침하세요. 차단된 경우 공유하는 휴대폰에서 먼저 **차단 해제**를 누르고 새 요청을 확인하세요.

**웹 승인**은 프록시를 따르는 앱에 공인 주소의 HTTP 80번과 HTTPS CONNECT 443번을 허용합니다. 처음 설정하면 둘 다 켜지고 저장한 설정은 유지됩니다. 일반 HTTP는 통신 내용이 노출될 수 있습니다. 웹 승인으로는 Connect 터널이나 다른 포트, UDP, ping을 사용할 수 없습니다. 다음에 같은 Wi-Fi에 연결할 때는 저장된 프록시 서버와 포트가 공유하는 휴대폰의 값과 일치하는지 확인하세요.

## 휴대폰에서 Connect 받기

1. 휴대폰에서 [첫 연결](CONNECT.md#첫-연결) 안내를 따라 하세요. 전용 브라우저만 쓰려면 **TCP·UDP와 ping**을 끄고 **설정 → 자동 연결 → 프록시 자동 검색**을 켜세요. 공유 중에 바꿨다면 공유를 다시 시작하세요.
2. 휴대폰에서 **보기**로 암호를 확인하고 노트북을 표시된 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하고, 화면의 `http://` 주소를 포트까지 브라우저에 입력하세요.
3. 두 화면의 노트북 IP가 같으면 휴대폰에서 **웹 승인**을 누르세요. 승인된 노트북만 파일을 받을 수 있습니다. 신뢰하는 기기만 승인하세요.
4. **zRelay Connect 다운로드**에서 추천 운영체제를 확인한 뒤 프로세서를 선택하세요. Apple Silicon을 쓰는 Mac도 브라우저에서는 Intel로 표시될 수 있습니다. **이 Mac에 관하여**에서 확인하세요.

| 노트북 | 선택할 ZIP | 압축을 푼 폴더에서 실행하는 방법 |
|---|---|---|
| Mac | Apple Silicon은 `macos-arm64`, Intel은 `macos-amd64` | 메뉴 막대 앱 `zRelay.app` |
| Windows | x64는 `windows-amd64`, Arm은 `windows-arm64` | `zRelay.exe` |
| Linux | x86_64는 `linux-amd64`, aarch64는 `linux-arm64` | `zrelay` |

휴대폰 앱에는 ZIP 6개가 모두 들어 있습니다. 앱은 선택한 파일을 전용 Wi-Fi로 전송하며, 안드로이드에서 외부 파일을 내려받거나 실행하지 않습니다. 다운로드 항목이 없거나 다운로드가 차단되면 [PAC 주소](#pac-주소로-연결하기)를 사용하세요. 인터넷 연결 후 [릴리스](https://github.com/2lab-ai/zrelay/releases)에서도 Connect를 받을 수 있습니다.

**실행 전**에 [ZIP의 SHA-256을 확인](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing)하고 휴대폰의 **Connect 다운로드 검증**에서 같은 파일을 선택해 대조하세요. 별도로 확인한 해당 릴리스의 해시도 쓸 수 있습니다. Mac에서는 `shasum -a 256`, PowerShell에서는 `Get-FileHash -Algorithm SHA256`, Linux에서는 `sha256sum` 뒤에 ZIP 파일 이름을 입력하세요. 같은 로컬 HTTP 페이지에서 받은 해시는 파일 손상을 확인하는 데 쓸 수 있지만, 파일의 출처까지 검증하지는 못합니다. 운영체제가 실행을 차단하면 보안 설정을 유지하고 PAC로 연결하세요.

## 처음 한 번 휴대폰 등록하기

zRelay용으로 바꾼 프록시나 PAC 설정을 원래대로 돌리고 ZIP 폴더 전체의 압축을 푸세요. Connect는 한 번에 하나만 실행하세요.

**Mac 메뉴**에서 연결하려면 `zRelay.app`을 열고 [Mac 기기 코드와 IP를 대조](CONNECT.md#approve-mac-ko)하세요. 휴대폰에서 **한 번 승인**을 누르세요. 파일을 받을 때 한 승인만으로는 Mac 키가 승인되지 않습니다. Connect가 승인 서명을 확인하면 관리자 권한을 요청합니다. Mac 메뉴와 맞도록 휴대폰 앱도 업데이트하세요.

**Windows·Linux와 터미널**에서는 처음 등록할 때 [휴대폰의 12자리 코드](CONNECT.md#manual-pairing-ko)를 입력하세요. 모든 앱 연결 시 양쪽 화면에서 임시 Connect 기기 코드와 노트북 Wi-Fi IP를 대조하고 휴대폰에서 **한 번 승인**을 누르세요. 이 임시 키는 휴대폰에 등록할 수 없습니다.

**Mac 로그인 시 자동 연결**을 쓰려면 `zRelay.command`에서 [**자동 설정**](CONNECT.md#mac-wi-fi-ko)을 선택하세요. Mac 기기 코드와 IP를 대조한 뒤 Mac 키를 등록하세요. 관리자 암호는 시스템 권한 창에만 입력하세요. 터미널에서 한국어 안내를 보려면 명령에 `-lang ko`를 붙이세요.

- **[모든 앱](CONNECT.md#모든-앱)**을 쓰려면 연결할 때마다 관리자 권한을 허용하세요. **모든 앱 연결 완료**가 뜨면 평소 쓰던 앱을 여세요. Connect는 네트워크 경로와 Cloudflare DNS(`1.1.1.1`, `1.0.0.1`)를 임시로 설정합니다. Windows 10 버전 2004 이상에서는 동봉된 `wintun.dll`을 실행 파일과 같은 폴더에 두고 UAC 요청을 승인하세요. Linux에는 IPv6, `pkexec`, `iproute2`, `resolvectl`, systemd-resolved의 로컬 DNS 스텁이 필요합니다.
- **[전용 브라우저](CONNECT.md#전용-브라우저-자동-설정)**를 쓰려면 새로 열린 Chrome 또는 Edge 창에서 접속하세요. Linux에서는 Chromium도 지원합니다. 연결이 끊기면 전용 창이 닫히므로 작업을 먼저 저장하세요. Mac과 Windows에서는 [로그인 시 브라우저 자동 실행](CONNECT.md#로그인할-때-자동-실행하기)도 가능합니다. 브라우저 로그인 도우미로는 모든 앱을 시작할 수 없습니다.

사용 중에는 Connect를 켜 두세요. 같은 IP에 이전 임시 키 승인이 남은 상태에서 Connect를 다시 시작했다면 휴대폰에서 해당 IP를 **차단 → 차단 해제**한 뒤 다시 시도하세요. 터미널에서 `r`과 Enter를 누르면 다시 연결하고 `q`와 Enter를 누르면 종료합니다. 휴대폰을 찾지 못하면 실행 명령 뒤에 `-host`와 휴대폰의 사설 IPv4 주소를 붙이세요.

## PAC 주소로 연결하기

시스템 프록시를 따르는 브라우저를 사용한다면 안내 페이지에서 `/proxy.pac`로 끝나는 주소 전체를 복사하세요. Connect를 설치하거나 자동 검색을 켤 필요가 없습니다. 원래 설정을 기록하고 한 가지 방법만 사용하세요. 다른 네트워크로 옮길 때는 원래 설정으로 복원하세요.

| 운영체제 | 주소를 붙여 넣을 위치 |
|---|---|
| [macOS](https://support.apple.com/ko-kr/guide/mac-help/mchlp25912/27/mac/27) | 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → **자동 프록시 구성** |
| [Windows](https://support.microsoft.com/ko-kr/windows/experience/connectivity-networking/use-a-proxy-server-in-windows) | 설정 → 네트워크 및 인터넷 → 프록시 → **설정 스크립트 사용** → 설정 |
| [GNOME](https://help.gnome.org/gnome-help/net-proxy.html) | 네트워크 → 네트워크 프록시 → **자동** |

새 HTTPS 사이트를 열어 보세요. 접속이 안 되면 안내 페이지에서 **요청** 옆 숫자가 늘어나는지 확인하세요. 외부 인터넷에 연결되지 않아도 로컬 안내 페이지는 열립니다.

## Mac의 자동 프록시 인식 스위치는 어떻게 작동하나요?

**Wi-Fi에 접속할 때 macOS 권한 창을 띄우려면 [Connect 자동 설정](CONNECT.md#mac-wi-fi-ko)을 사용하세요.** Mac의 **자동 프록시 인식**은 네트워크에서 프록시 설정 파일의 주소만 찾습니다. 이 스위치만으로는 모든 앱을 시작하거나 ping과 Tailscale을 연결할 수 없습니다. [WPAD](https://learn.microsoft.com/en-us/windows/win32/winhttp/winhttp-autoproxy-support)는 보통 DHCP나 DNS를 이용합니다. zRelay는 Android의 [Wi-Fi Direct](https://developer.android.com/reference/android/net/wifi/p2p/WifiP2pConfig.Builder) DHCP·DNS 설정을 변경하지 않으므로 이 스위치만 켜면 주소를 찾지 못할 수 있습니다.

zRelay는 화면에 표시된 프록시 포트의 `/proxy.pac`와 `/wpad.dat`에서 같은 설정 파일을 제공합니다. 자동 검색을 켜면 휴대폰의 전용 Wi-Fi 주소에서 80번 포트로도 `/wpad.dat` 제공을 시도하고 결과를 화면에 표시합니다. **80번 포트를 사용할 수 없어도 Connect 또는 PAC 주소로 연결할 수 있습니다.** 외부 웹 요청을 전달하려면 휴대폰에서 노트북을 승인해야 합니다.
