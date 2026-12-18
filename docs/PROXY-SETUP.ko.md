# 노트북에서 인터넷 연결하기

[English](PROXY-SETUP.md) · [전체 터널](#전체-터널) · [연결 상태 점검](CONNECT.md#승인했는데-사이트가-안-열릴-때)

**노트북에 인터넷이 안 돼도 휴대폰에 표시된 주소부터 열어 보세요.** 안내 페이지와 휴대폰에 들어 있는 Connect 파일은 전용 Wi-Fi로 직접 받습니다. 프록시를 설정하기 전에도 열 수 있습니다.

Connect의 기본 웹 모드에서는 전용 브라우저 창을 엽니다. SSH, UDP나 다른 앱을 쓰려면 Wi-Fi를 열기 전에 [전체 터널](#전체-터널)을 켜고 아래의 관리자용 명령을 사용하세요.

## 휴대폰에서 Connect 받기

1. zRelay의 **설정 → 자동 연결**에서 **프록시 자동 검색**과 **연결 안내 자동 열기**를 켜고 **저장**을 누르세요. **Wi-Fi 열기**를 누르세요. 공유 중에 설정을 바꿨다면 공유를 다시 시작하세요.
2. 노트북에서 휴대폰에 표시된 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하고, 화면의 `http://` 주소를 포트까지 브라우저에 입력하세요.
3. 두 화면의 노트북 IP가 같으면 휴대폰에서 **승인**을 누르세요. 승인된 노트북만 파일을 받을 수 있습니다. 신뢰하는 기기만 승인하세요.
4. **zRelay Connect 다운로드**에서 추천 운영체제를 확인한 뒤 프로세서를 선택하세요. Apple Silicon을 쓰는 Mac도 브라우저에서는 Intel로 표시될 수 있습니다. **이 Mac에 관하여**에서 확인하세요.

| 노트북 | 선택할 ZIP | 웹 모드 실행 명령 |
|---|---|---|
| Mac | Apple Silicon은 `macos-arm64`, Intel은 `macos-amd64` | `./zRelay-Connect` |
| Windows | x64는 `windows-amd64`, Arm은 `windows-arm64` | PowerShell에서 `.\zRelay-Connect.exe` |
| Linux | x86_64는 `linux-amd64`, aarch64는 `linux-arm64` | `./zRelay-Connect` |

휴대폰 앱에는 ZIP 6개가 모두 들어 있습니다. 앱은 선택한 파일을 전용 Wi-Fi로 전송하며, 안드로이드에서 외부 파일을 내려받거나 실행하지 않습니다. 다운로드 항목이 없거나 다운로드가 차단되면 [PAC 주소](#pac-주소로-연결하기)를 사용하세요. 인터넷 연결 후 [릴리스](https://github.com/2lab-ai/zrelay/releases)에서도 Connect를 받을 수 있습니다.

**압축을 풀기 전**에 [ZIP의 SHA-256을 확인](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing)하고 휴대폰의 **Connect 다운로드 검증**에서 같은 파일을 선택해 대조하세요. 별도로 확인한 해당 릴리스의 해시도 쓸 수 있습니다. Mac에서는 `shasum -a 256`, PowerShell에서는 `Get-FileHash -Algorithm SHA256`, Linux에서는 `sha256sum` 뒤에 ZIP 파일 이름을 입력하세요. 같은 로컬 HTTP 페이지에서 받은 해시는 파일 손상을 확인하는 데 쓸 수 있지만, 파일의 출처까지 검증하지는 못합니다. 운영체제가 실행을 차단하면 보안 설정을 유지하고 PAC로 연결하세요.

## 처음 한 번 휴대폰 등록하기

터미널에서 위 명령을 실행한 뒤 휴대폰의 **12자리 연결 코드**를 입력하세요. 실행 명령 끝에 `-lang ko`를 붙이면 한국어 안내가 나옵니다. Connect는 휴대폰의 공개 키 지문을 저장하고 로컬 네트워크에서 응답의 서명을 확인합니다. 자동 검색을 켜면 이 Wi-Fi에 연결된 기기가 승인 전에도 앱 설치별 공개 키를 요청할 수 있습니다.

Connect를 실행해 둔 상태에서 새로 열린 Chrome 또는 Edge 전용 창으로 접속하세요. Linux에서는 Chromium도 지원합니다. 공유를 새로 시작할 때마다 휴대폰에서 노트북 IP를 확인하고 다시 승인하세요. 연결이 끊기면 전용 창이 닫히므로 작업을 먼저 저장하세요.

터미널에 `r`을 입력하고 Enter를 누르면 다시 연결하고, `q`를 입력하고 Enter를 누르면 종료합니다. 휴대폰을 찾지 못하면 실행 명령 끝에 `-host`와 휴대폰에 표시된 사설 IPv4 주소를 차례로 붙여 다시 실행하세요. Mac과 Windows에서는 [로그인할 때 Connect를 자동 실행](CONNECT.md#로그인할-때-자동-실행하기)할 수도 있습니다.

## 전체 터널

1. 휴대폰의 **설정 → 프록시 → 전체 터널**을 켜고 저장한 뒤 새로 공유를 시작하세요. 자동 검색과 HTTPS가 함께 켜집니다. 전용 Wi-Fi에 연결하세요. 파일이 필요하면 노트북을 승인해 ZIP을 받은 뒤 폰에서 먼저 검증하세요.
2. 다른 Connect 세션을 종료하고 DNS 설정을 기록하세요. [운영체제별 조건](CONNECT.md#전체-터널)을 확인하세요. 압축을 푼 폴더에서 Mac과 Linux는 `sudo ./zRelay-Connect -full -lang ko`를 실행하세요. Windows는 아키텍처에 맞는 공식 서명본 [Wintun](https://www.wintun.net/) DLL을 실행 파일 옆에 두고 관리자 PowerShell에서 `.\zRelay-Connect.exe -full -lang ko`를 실행하세요. Connect는 자동으로 관리자 권한을 얻지 않습니다.
3. 안내를 읽고 `yes`를 입력하세요. 등록 요청이 뜨면 폰의 12자리 연결 코드를 입력하세요. 폰에서 승인 대기 중인 IP가 노트북과 같으면 승인하세요. 사용 중에는 터미널을 열어 두세요. `q`와 Enter 또는 Ctrl+C로 종료하면 경로와 DNS를 복원합니다. Mac에서 강제 종료한 경우에는 Wi-Fi의 DNS가 바뀐 채로 남아 있으면 직접 복원하세요.

이 모드에서는 백그라운드 앱을 포함해 공개 인터넷의 TCP·UDP 통신을 중계합니다. 기본 DNS는 `1.1.1.1`입니다. 변경하려면 실행 명령 끝에 `-dns`와 DNS 서버의 공인 IPv4 주소를 붙이세요. 전용 Wi-Fi 구간에 VPN 암호화가 추가되지는 않습니다. 사설망 목적지와 외부에서 들어오는 포트 포워딩은 지원하지 않습니다.

## PAC 주소로 연결하기

시스템 프록시를 따르는 브라우저를 사용한다면 안내 페이지에서 `/proxy.pac`로 끝나는 주소 전체를 복사하세요. Connect를 설치하거나 자동 검색을 켤 필요가 없습니다. 원래 설정을 기록하고 한 가지 방법만 사용하세요. 다른 네트워크로 옮길 때는 원래 설정으로 복원하세요.

| 운영체제 | 주소를 붙여 넣을 위치 |
|---|---|
| [macOS](https://support.apple.com/ko-kr/guide/mac-help/mchlp25912/27/mac/27) | 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → **자동 프록시 구성** |
| [Windows](https://support.microsoft.com/ko-kr/windows/experience/connectivity-networking/use-a-proxy-server-in-windows) | 설정 → 네트워크 및 인터넷 → 프록시 → **설정 스크립트 사용** → 설정 |
| [GNOME](https://help.gnome.org/gnome-help/net-proxy.html) | 네트워크 → 네트워크 프록시 → **자동** |

새 HTTPS 사이트를 열어 보세요. 접속이 안 되면 안내 페이지에서 **요청** 옆 숫자가 늘어나는지 확인하세요. 외부 인터넷에 연결되지 않아도 로컬 안내 페이지는 열립니다.

## Mac의 자동 프록시 인식 스위치는 어떻게 작동하나요?

**자동 프록시 인식**을 켜면 Mac이 네트워크에서 프록시 설정 파일의 주소를 찾습니다. [WPAD](https://learn.microsoft.com/en-us/windows/win32/winhttp/winhttp-autoproxy-support)는 보통 DHCP나 DNS를 이용합니다. zRelay는 Android의 [Wi-Fi Direct](https://developer.android.com/reference/android/net/wifi/p2p/WifiP2pConfig.Builder) DHCP·DNS 설정을 변경하지 않으므로 이 스위치만 켜면 주소를 찾지 못할 수 있습니다.

zRelay는 화면에 표시된 프록시 포트의 `/proxy.pac`와 `/wpad.dat`에서 같은 설정 파일을 제공합니다. 자동 검색을 켜면 휴대폰의 전용 Wi-Fi 주소에서 80번 포트로도 `/wpad.dat` 제공을 시도하고 결과를 화면에 표시합니다. **80번 포트를 사용할 수 없어도 Connect 또는 PAC 주소로 연결할 수 있습니다.** 외부 웹 요청을 전달하려면 휴대폰에서 노트북을 승인해야 합니다.
