# 노트북에서 인터넷 연결하기

[English](PROXY-SETUP.md) · [연결 상태 점검](CONNECT.md#승인했는데-사이트가-안-열릴-때)

**노트북에 인터넷이 안 돼도 휴대폰에 표시된 주소부터 열어 보세요.** 안내 페이지와 휴대폰에 들어 있는 Connect 파일은 전용 Wi-Fi로 직접 받습니다. 프록시를 설정하기 전에도 열 수 있습니다.

## 휴대폰에서 Connect 받기

1. 휴대폰 첫 화면에서 **모든 앱**을 켠 뒤 **Wi-Fi 열기**를 누르세요. 전용 브라우저만 쓰려면 **TCP·UDP와 ping**을 끄고 **설정 → 자동 연결 → 프록시 자동 검색**을 켜세요. 공유 중에 바꿨다면 공유를 다시 시작하세요.
2. 노트북에서 휴대폰에 표시된 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하고, 화면의 `http://` 주소를 포트까지 브라우저에 입력하세요.
3. 두 화면의 노트북 IP가 같으면 휴대폰에서 **승인**을 누르세요. 승인된 노트북만 파일을 받을 수 있습니다. 신뢰하는 기기만 승인하세요.
4. **zRelay Connect 다운로드**에서 추천 운영체제를 확인한 뒤 프로세서를 선택하세요. Apple Silicon을 쓰는 Mac도 브라우저에서는 Intel로 표시될 수 있습니다. **이 Mac에 관하여**에서 확인하세요.

| 노트북 | 선택할 ZIP | 압축을 푼 폴더에서 실행하는 방법 |
|---|---|---|
| Mac | Apple Silicon은 `macos-arm64`, Intel은 `macos-amd64` | `zRelay.command`를 열어 자동 설정 또는 이번만 선택 |
| Windows | x64는 `windows-amd64`, Arm은 `windows-arm64` | PowerShell에서 `.\zRelay-Connect.exe` |
| Linux | x86_64는 `linux-amd64`, aarch64는 `linux-arm64` | `./zRelay-Connect` |

휴대폰 앱에는 ZIP 6개가 모두 들어 있습니다. 앱은 선택한 파일을 전용 Wi-Fi로 전송하며, 안드로이드에서 외부 파일을 내려받거나 실행하지 않습니다. 다운로드 항목이 없거나 다운로드가 차단되면 [PAC 주소](#pac-주소로-연결하기)를 사용하세요. 인터넷 연결 후 [릴리스](https://github.com/2lab-ai/zrelay/releases)에서도 Connect를 받을 수 있습니다.

**실행 전**에 [ZIP의 SHA-256을 확인](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing)하고 휴대폰의 **Connect 다운로드 검증**에서 같은 파일을 선택해 대조하세요. 별도로 확인한 해당 릴리스의 해시도 쓸 수 있습니다. Mac에서는 `shasum -a 256`, PowerShell에서는 `Get-FileHash -Algorithm SHA256`, Linux에서는 `sha256sum` 뒤에 ZIP 파일 이름을 입력하세요. 같은 로컬 HTTP 페이지에서 받은 해시는 파일 손상을 확인하는 데 쓸 수 있지만, 파일의 출처까지 검증하지는 못합니다. 운영체제가 실행을 차단하면 보안 설정을 유지하고 PAC로 연결하세요.

## 처음 한 번 휴대폰 등록하기

zRelay용으로 바꾼 프록시나 PAC 설정을 원래대로 돌리세요.

**Mac에서 모든 앱을 자동으로 연결하려면** 검증한 ZIP을 `~/Applications`처럼 계속 사용할 로컬 폴더에 푸세요. 로그인 시 브라우저 자동 실행을 켜 뒀다면 먼저 작업을 저장하고 Connect 폴더에서 `./zRelay-Connect -autostart disable`을 실행하세요. `zRelay.command`를 열고 **자동 설정**을 선택한 뒤 두 가지 코드로 [휴대폰과 Mac을 각각 등록](CONNECT.md#mac-wi-fi-ko)하세요. 연결할 때마다 macOS 권한 창에서 Touch ID가 표시되면 지문으로, 그 외에는 관리자 암호로 승인하세요. 웹페이지에는 관리자 암호를 입력하지 마세요.

**수동으로 연결하려면** Mac에서 **이번만**을 선택하거나 실행 파일을 옵션 없이 실행하세요. 휴대폰의 **12자리 연결 코드**를 입력하세요. 한국어 안내가 필요하면 실행 명령에 `-lang ko`를 붙이세요. Connect는 휴대폰의 공개 키 지문을 저장하고 서명된 연결 방식을 확인합니다. 자동 검색을 켜면 이 Wi-Fi의 기기가 승인 전에도 앱 설치별 공개 키를 요청할 수 있습니다.

- **[모든 앱](CONNECT.md#모든-앱)**을 쓰려면 연결할 때마다 관리자 권한을 허용하세요. **모든 앱 연결 완료**가 뜨면 평소 쓰던 앱을 여세요. Connect는 네트워크 경로와 Cloudflare DNS(`1.1.1.1`, `1.0.0.1`)를 임시로 설정합니다. Windows 10 버전 2004 이상에서는 동봉된 `wintun.dll`을 실행 파일과 같은 폴더에 두고 UAC 요청을 승인하세요. Linux에는 IPv6, `pkexec`, `iproute2`, `resolvectl`, systemd-resolved의 로컬 DNS 스텁이 필요합니다.
- **[전용 브라우저](CONNECT.md#전용-브라우저-자동-설정)**를 쓰려면 새로 열린 Chrome 또는 Edge 창에서 접속하세요. Linux에서는 Chromium도 지원합니다. 연결이 끊기면 전용 창이 닫히므로 작업을 먼저 저장하세요. Mac과 Windows에서는 [로그인 시 브라우저 자동 실행](CONNECT.md#로그인할-때-자동-실행하기)도 가능합니다. 브라우저 로그인 도우미로는 모든 앱을 시작할 수 없습니다.

수동 연결에서는 Connect를 켜 두고 공유를 시작할 때마다 휴대폰에서 노트북 IP를 다시 승인하세요. 터미널에서 `r`과 Enter를 누르면 다시 연결합니다. `q`와 Enter를 누르면 설정을 정리하고 종료합니다. 휴대폰을 찾지 못하면 실행 명령 뒤에 `-host`와 휴대폰에 표시된 사설 IPv4 주소를 붙여 다시 실행하세요.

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
