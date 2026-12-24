# zRelay Privacy Policy

Developer · 2lab.ai Inc.

Privacy inquiries · z@2lab.ai

## When you start sharing

zRelay opens a private Wi-Fi network. It uses Wi-Fi and network state to connect laptops and other phones and choose an internet connection. Android 11 and 12 require location permission for Wi-Fi setup. Later versions use Nearby devices. zRelay does not read your GPS coordinates or infer your location. Notifications show sharing status. While a device asks for access, they also show its Wi-Fi IP and, for a laptop, its device code. A session can continue in the background and while locked, and may reconnect after an interruption. Use Stop sharing in the app or notification to end it.

Both Wi-Fi QR codes contain the private Wi-Fi name and password. The code for another phone uses the standard Wi-Fi format. When discovery is ready, the code for a laptop also includes the fingerprint of this installation’s public key so Connect can verify the phone. Show the codes only to trusted devices. Scanning can join Wi-Fi. It does not approve forwarding, change proxy settings or install an app.

## What leaves your phone

Nearby devices can see the network name. Devices on the private network can request setup details, including local addresses, port, proxy settings and their own approval status. Optional discovery also returns a signed session identifier and a public key that can identify this installation across sessions, even before approval. The private key stays in Android Keystore. An approved address can read its own connection and error counts. The sharing phone still controls approval, blocking and the session data limit.

## Web access for another phone

On another phone, set a manual proxy or proxy auto-configuration (PAC) URL for this Wi-Fi. Only apps that use the proxy can access the web through zRelay. A first request can wait briefly while you compare the other phone’s Wi-Fi IP and tap Allow web on the sharing phone. Approval applies to that address for this session, subject to blocking, idle expiry and the shared data limit. It does not allow other TCP ports, UDP, ping or All apps.

After you accept the sharing notice, new and reset settings allow plain HTTP on port 80 and HTTPS via CONNECT on port 443. Saved protocol choices are preserved. Plain HTTP can expose URLs, cookies, headers and page contents in transit. Use HTTPS when possible. To disable plain HTTP for the web proxy, turn it off in Settings → Advanced.

The proxy forwards approved requests, including those from apps running in the background. Android resolves hostnames sent to the proxy. DNS providers and network operators may observe connection details. Sites receive requests and the internet connection’s public IP address. The optional web test opens example.com. Those providers and sites apply their own retention policies.

While the connected devices together upload more than 64 KB per second, the phone sends Cloudflare’s DNS server (1.1.1.1) up to ten small questions per second to measure the delay and adjust the upload speed. They ask about the DNS root and contain no name or address that you or a connected device use. Cloudflare can see the internet connection’s public IP address.

## Laptop connections

When TCP, UDP and ping are enabled, a laptop with separate full access can send traffic to public servers on any TCP or UDP port and request ICMP Echo checks from the phone. With discovery off, Manual laptop access requires separate confirmation of the laptop’s IP. The phone tells approved laptops the connection limit and whether multiple streams can share one connection. The servers see your connection’s public IP address. Use encrypted applications. zRelay does not add encryption.

With All apps, Connect requests administrator permission to set temporary routes and Cloudflare DNS (1.1.1.1 and 1.0.0.1) on the laptop. System DNS queries can reach Cloudflare through the phone. Applications using their own resolvers may contact other providers. The phone checks ping with a separate Echo request. The original ping payload stays on the laptop.

When both devices support it, All apps can send the phone a temporary identifier for each UDP source port and IP family. It lets the phone reuse a socket across approved destinations. Servers may see the same source port and associate those requests. The identifier stays within the local session.

zRelay handles destination names in memory and tunnels HTTPS without intercepting or decrypting TLS. Local setup uses HTTP and discovery can use UDP. Signatures verify origin but do not encrypt messages. Local addresses can be reassigned. Block addresses you no longer use.

## QR scanning and optional checks on Mac

When you choose to scan a QR, zRelay uses the Mac camera and processes the images locally without saving them. macOS requires Location Services permission to verify the Wi-Fi name. zRelay does not request your coordinates.

The menu bar app reads local interface counters and Homebrew Tailscale status. Opening the device picker reads device names and Tailscale addresses. Starting ping sends ICMP checks to the selected device about every five seconds and a separate path check after each reply. Tailscale may route these checks through a relay. The selection and recent results stay in memory until you stop the check or quit.

Refresh network and ping sends HTTPS HEAD requests to Google (www.gstatic.com) and Cloudflare (cp.cloudflare.com). Automatic HTTPS checks are off at launch. If enabled, they repeat about every 30 seconds. The providers receive your public IP address and request metadata under their own policies. zRelay sends no cookies or device list, follows no redirects and stores no response body. These checks may use mobile data even when the zRelay tunnel is disconnected.

## Storage and deletion

The developer runs no server that this traffic passes through. zRelay has no user accounts, ads or analytics, does not sell data and does not save visited sites or message bodies. Local addresses, approvals and usage counts are kept in memory for the session. The last ten service events, including times and power status, stay on the phone until replaced or cleared under Settings → Connection history. Copy places this history on the system clipboard.

For signed All apps approval, Connect sends its public key and a signature to the phone over local HTTP. The Mac menu app keeps its private key locally. The public key can identify the same Mac across sessions. Only use Remember this Mac for a trusted Mac with a persistent key. This choice saves the full SHA-256 fingerprint on the phone for automatic approval on later connections. Remembered Macs → Forget removes the fingerprint and blocks the current connection. Blocking the identified Mac also removes its fingerprint.

For manual All apps sessions on Windows, Linux or in a terminal, Connect first verifies the saved phone identity. It uses a temporary key to request approval. Compare the device code and IP and choose Allow once. Connect keeps this key in memory only until the process exits. A saved phone fingerprint is separate from this temporary key.

The app keeps your sharing notice choice and settings, the saved Wi-Fi name, a password encrypted using Android Keystore and any pairing identity across sessions. Android app storage can also hold a restart marker. Clear app storage or uninstall to remove local app data.

Other devices can retain Wi-Fi credentials and proxy settings. After sharing, restore the previous proxy or PAC setting on each receiving device. To remove saved Wi-Fi credentials, forget the network on that device. To delete the saved phone fingerprint in zRelay Connect, quit Connect and run it with -forget.

---

# zRelay 개인정보 처리방침

개발자 · 2lab.ai Inc.

개인정보 문의 · z@2lab.ai

## 공유를 시작하면

zRelay는 전용 Wi-Fi를 열고 네트워크 상태를 확인해 노트북과 다른 휴대폰을 연결하고 인터넷 회선을 선택합니다. Android 11·12에서는 Wi-Fi 설정에 위치 권한이 필요하고, 이후 버전에서는 주변 기기 권한을 사용합니다. GPS 좌표를 읽거나 위치를 추정하지 않습니다. 알림으로 공유 상태를 표시합니다. 기기가 승인을 요청하는 동안에는 그 기기의 Wi-Fi IP도 표시하고, 노트북이면 기기 코드도 표시합니다. 앱을 나가거나 화면을 잠근 뒤에도 공유가 계속될 수 있고, 중단된 연결을 복구할 수 있습니다. 앱이나 알림에서 공유 종료를 누르면 중지됩니다.

두 Wi-Fi QR 코드에는 모두 전용 Wi-Fi 이름과 암호가 들어 있습니다. 다른 휴대폰용 QR은 표준 Wi-Fi 형식을 사용합니다. 자동 검색이 준비되면 노트북용 QR에는 Connect가 휴대폰을 확인할 수 있도록 이 앱의 공개키 지문도 들어갑니다. QR은 신뢰하는 기기에만 보여 주세요. 스캔하면 Wi-Fi에 연결할 수 있습니다. 인터넷 사용이 승인되거나 프록시 설정이 바뀌거나 앱이 설치되지는 않습니다.

## 휴대폰 밖으로 전달되는 정보

주변 기기에는 Wi-Fi 이름이 보입니다. 전용망에 접속한 기기는 로컬 주소, 포트, 프록시 설정과 자신의 승인 상태를 조회할 수 있습니다. 자동 검색을 켜면 승인 전에도 서명된 세션 정보와 공개키를 요청할 수 있습니다. 공개키로 여러 세션에 걸쳐 같은 앱 설치를 식별할 수 있습니다. 개인키는 Android Keystore에 보관합니다. 승인된 기기는 자신의 연결 및 오류 건수를 확인할 수 있습니다. 공유하는 휴대폰이 승인, 차단과 이번 공유의 데이터 한도를 계속 관리합니다.

## 다른 휴대폰의 웹 연결

다른 휴대폰에서 이 Wi-Fi의 프록시를 수동으로 설정하거나 프록시 자동 구성(PAC) 주소를 입력하세요. 프록시를 사용하는 앱만 zRelay를 통해 웹에 접속할 수 있습니다. 첫 요청은 다른 휴대폰의 Wi-Fi IP를 대조하고 공유하는 휴대폰에서 ‘웹 승인’을 누를 때까지 잠시 대기할 수 있습니다. 이번 공유에서 해당 주소만 승인하며 차단, 미사용 시 승인 만료와 공유 데이터 한도가 적용됩니다. 다른 TCP 포트, UDP, ping 또는 ‘모든 앱’은 허용하지 않습니다.

처음 설치하거나 설정을 초기화한 뒤 공유에 동의하면 일반 HTTP 80번과 HTTPS CONNECT 443번을 기본으로 허용합니다. 프로토콜을 직접 선택해 저장한 경우 그 설정을 유지합니다. 일반 HTTP는 전송 중 주소, 쿠키, 헤더와 페이지 내용이 노출될 수 있습니다. 가능하면 HTTPS를 사용하세요. 설정 → 고급에서 웹 프록시의 일반 HTTP를 끌 수 있습니다.

프록시는 승인한 기기에서 백그라운드 앱이 보낸 요청도 대신 보냅니다. Android가 프록시로 받은 도메인을 조회하며, DNS 제공자와 통신망 사업자는 연결 정보를 볼 수 있습니다. 웹사이트는 요청과 인터넷 회선의 공인 IP 주소를 받습니다. 웹 연결 테스트를 선택하면 example.com이 열립니다. 각 사업자와 사이트의 보관 정책은 별도로 적용됩니다.

연결된 기기들이 합쳐서 초당 64KB 넘게 업로드하는 동안 휴대폰이 Cloudflare DNS 서버(1.1.1.1)에 작은 질의를 초당 최대 10개 보내 지연을 재고 업로드 속도를 조절합니다. DNS 루트를 묻는 질의이며 사용자나 연결된 기기가 찾은 이름과 주소는 들어가지 않습니다. Cloudflare는 인터넷 회선의 공인 IP 주소를 볼 수 있습니다.

## 노트북 연결

TCP·UDP와 ping을 켜고 노트북의 전체 접근을 별도로 승인하면 공인 서버의 모든 TCP·UDP 포트로 데이터를 보내고 휴대폰으로 ICMP Echo 응답을 확인할 수 있습니다. 자동 검색을 끈 경우 ‘노트북 수동 승인’에서 노트북 IP를 별도로 확인해야 합니다. 휴대폰은 승인한 노트북에 동시 연결 한도와 여러 통신이 한 연결을 공유할 수 있는지 알립니다. 서버에 회선의 공인 IP가 전달됩니다. zRelay는 별도로 암호화하지 않으므로 자체 암호화를 지원하는 앱을 사용하세요.

모든 앱을 켜면 Connect가 관리자 권한을 요청해 노트북의 경로와 Cloudflare DNS(1.1.1.1, 1.0.0.1)를 임시 설정합니다. 시스템 DNS 질의는 휴대폰을 거쳐 Cloudflare로 전달될 수 있습니다. 자체 DNS 설정이 있는 앱은 다른 제공자를 사용할 수 있습니다. 휴대폰에서 별도 Echo 요청으로 응답을 확인하며 원래 ping 본문은 노트북에 남습니다.

양쪽 기기가 지원하면 모든 앱 모드에서 UDP 출발지 포트와 IP 버전별로 임시 식별자를 휴대폰에 보냅니다. 휴대폰은 이 값으로 승인된 여러 목적지에 같은 소켓을 사용할 수 있습니다. 여러 서버에서 같은 출발지 포트가 보여 요청 간 연관성을 파악할 수 있습니다. 식별자는 로컬 연결 중에만 사용합니다.

zRelay는 목적지 이름을 메모리에서 처리하고 HTTPS를 터널로 전달합니다. TLS를 가로채거나 복호화하지 않습니다. 전용망의 설정 페이지는 HTTP를 쓰며 자동 검색은 UDP도 사용합니다. 전자서명은 발신자 확인용이며 내용을 암호화하지 않습니다. 로컬 IP가 다른 기기에 재배정될 수 있으므로 더 이상 사용하지 않는 주소는 차단하세요.

## Mac의 QR 스캔과 선택형 네트워크 검사

QR을 스캔할 때 zRelay는 Mac 카메라를 사용하고 이미지를 Mac에서 처리한 뒤 저장하지 않습니다. macOS는 Wi-Fi 이름을 확인할 때 위치 서비스 권한을 요구합니다. zRelay는 좌표를 요청하지 않습니다.

메뉴 막대 앱은 Mac의 네트워크 인터페이스별 통신량과 Homebrew Tailscale의 로컬 상태를 읽습니다. 기기 선택 창을 열면 기기 이름과 Tailscale 주소를 조회합니다. ping을 시작하면 선택한 기기에 약 5초마다 ICMP 요청을 보내고 응답이 올 때마다 별도로 경로를 확인합니다. Tailscale은 이 요청을 중간 서버를 거쳐 보낼 수 있습니다. 선택한 기기와 최근 측정값은 검사를 중지하거나 앱을 종료할 때까지 메모리에만 둡니다.

‘네트워크 및 ping 새로 고침’을 누르면 Google(www.gstatic.com)과 Cloudflare(cp.cloudflare.com)에 HTTPS HEAD 요청을 보냅니다. 앱을 시작할 때 ‘HTTPS 자동 확인’은 꺼져 있습니다. 켜면 약 30초마다 요청을 보냅니다. 두 업체는 각자의 정책에 따라 공인 IP 주소와 요청 정보를 받습니다. zRelay는 쿠키나 기기 목록을 보내지 않고 리디렉션을 따라가지 않으며 응답 본문을 저장하지 않습니다. zRelay 터널을 끊은 상태에서도 모바일 데이터를 사용할 수 있습니다.

## 보관 및 삭제

개발자는 이 통신이 거치는 서버를 운영하지 않습니다. zRelay에는 계정, 광고, 분석 기능이 없습니다. 데이터를 판매하지 않으며 방문 사이트나 통신 본문을 기록하지 않습니다. 로컬 주소, 승인 상태와 사용량은 공유 중 메모리에 둡니다. 발생 시각과 전원 상태를 포함한 최근 서비스 기록 10건은 새 기록으로 대체되거나 설정 → 연결 기록에서 삭제할 때까지 휴대폰에 남습니다. 복사를 누르면 시스템 클립보드에 담깁니다.

‘모든 앱’ 연결을 요청할 때 Connect는 로컬 HTTP로 공개키와 서명을 휴대폰에 보냅니다. Mac 메뉴 앱은 개인키를 Mac에 보관합니다. 공개키로 같은 Mac을 여러 세션에 걸쳐 식별할 수 있습니다. 같은 키를 계속 사용하는 신뢰할 수 있는 Mac에만 ‘이 Mac 기억’을 선택하세요. 이때 다음 연결의 자동 승인을 위해 전체 SHA-256 지문을 휴대폰에 저장합니다. ‘기억한 Mac → 잊기’를 누르면 지문을 삭제하고 현재 연결을 차단합니다. 해당 Mac을 식별한 상태에서 차단해도 지문이 삭제됩니다.

Windows·Linux 또는 터미널에서 ‘모든 앱’을 수동으로 연결할 때는 Connect가 먼저 저장한 휴대폰 신원을 확인합니다. 승인 요청에는 임시 키를 사용합니다. 기기 코드와 IP를 대조한 뒤 ‘한 번 승인’을 선택하세요. Connect는 프로그램을 종료할 때까지 이 키를 메모리에만 보관합니다. 저장된 휴대폰 공개키 지문은 이 임시 키와 별개입니다.

공유 동의 여부, 앱 설정, 저장한 Wi-Fi 이름, Android Keystore로 암호화한 비밀번호와 페어링 정보는 공유가 끝나도 보관합니다. 세션 복구용 표시도 앱 저장소에 남을 수 있습니다. Android에서 앱 데이터를 지우거나 앱을 삭제하면 휴대폰에 저장된 앱 데이터가 삭제됩니다.

다른 기기에는 Wi-Fi 이름과 암호, 프록시 설정이 남을 수 있습니다. 공유가 끝나면 받는 기기에서 이전 프록시 또는 PAC 설정을 복원하세요. 저장한 Wi-Fi 이름과 암호를 삭제하려면 해당 기기에서 저장된 네트워크를 지우세요. zRelay Connect에 저장된 휴대폰 지문을 지우려면 Connect를 종료하고 -forget 옵션으로 실행하세요.
