# zRelay Privacy Policy

Developer · 2lab.ai Inc.

Privacy inquiries · z@2lab.ai

## When you start sharing

zRelay opens a private Wi-Fi network. It uses Wi-Fi and network state to connect laptops and choose an internet connection. Android 11 and 12 require location permission for Wi-Fi setup. Later versions use Nearby devices. zRelay does not read your GPS coordinates or infer your location. Notifications show sharing status. A session can continue in the background and while locked, and may reconnect after an interruption. Use Stop sharing in the app or notification to end it.

## What leaves your phone

Nearby devices can see the network name. Devices on the private network can request setup details, including local addresses, port, proxy settings and their own approval status. Optional discovery also returns a signed session identifier and a public key that can identify this installation across sessions, even before approval. The private key stays in Android Keystore. An approved address can read its own connection and error counts.

The proxy forwards traffic from approved local IP addresses, including requests made by laptop apps in the background. Android resolves hostnames sent to the proxy. DNS providers and network operators may observe connection details. Sites receive requests and the internet connection’s public IP address. The optional web test opens example.com. Those providers and sites apply their own retention policies.

If you enable TCP, UDP and ping, approved laptops can send traffic to public servers on any TCP or UDP port and request ICMP Echo checks from the phone. The phone tells approved laptops the connection limit and whether multiple streams can share one connection. The servers see your connection’s public IP address. Use encrypted applications. The relay does not add encryption.

With All apps, Connect requests administrator permission to set temporary routes and Cloudflare DNS (1.1.1.1 and 1.0.0.1) on the laptop. System DNS queries can reach Cloudflare through the phone. Applications using their own resolvers may contact other providers. The phone checks ping with a separate Echo request. The original ping payload stays on the laptop.

When both devices support it, All apps can send the phone a temporary identifier for each UDP source port and IP family. It lets the phone reuse a socket across approved destinations. Servers may see the same source port and associate those requests. The identifier stays within the local session.

zRelay handles destination names in memory and relays HTTPS without decrypting the content. Plain HTTP, if enabled, can expose URLs, cookies, headers and content to others on the path. Local setup uses HTTP and discovery can use UDP. Signatures verify origin but do not encrypt messages. Prefer HTTPS and only admit trusted devices. Local addresses can be reassigned.

## Optional checks on Mac

The menu bar app reads local interface counters and Homebrew Tailscale status. Opening the device picker reads device names and Tailscale addresses. Starting ping sends ICMP checks to the selected device about every five seconds and a separate path check after each reply. Tailscale may route these checks through a relay. The selection and recent results stay in memory until you stop the check or quit.

Refresh network and ping sends HTTPS HEAD requests to Google (www.gstatic.com) and Cloudflare (cp.cloudflare.com). Automatic HTTPS checks are off at launch. If enabled, they repeat about every 30 seconds. The providers receive your public IP address and request metadata under their own policies. zRelay sends no cookies or device list, follows no redirects and stores no response body. These checks may use mobile data even when the zRelay tunnel is disconnected.

## Storage and deletion

The developer runs no relay server for this traffic. zRelay has no user accounts, ads or analytics, does not sell data and does not save visited sites or message bodies. Local addresses, approvals and usage counts are kept in memory for the session. The last ten service events, including times and power status, stay on the phone until replaced or cleared under Settings → Screen lock → Connection history. Copy places this history on the system clipboard.

With All apps, Connect on a Mac can send a public key and signature to the paired phone over local HTTP. This key can identify the Mac across sessions. The Mac keeps its private key locally. Only if you choose Remember this Mac does the phone save the full SHA-256 fingerprint for automatic approval on later connections. On the phone, select Remembered Macs → Forget to delete the fingerprint and block the current connection. Blocking the identified Mac also removes its fingerprint.

The app keeps your sharing notice choice and settings, the saved Wi-Fi name, a password encrypted using Android Keystore and any pairing identity across sessions. Android app storage can also hold a restart marker. Clear app storage or uninstall to remove local app data. Separately forget the Wi-Fi network on the laptop. If using zRelay Connect, quit it and run it with -forget to remove its saved phone fingerprint.

---

# zRelay 개인정보 처리방침

개발자 · 2lab.ai Inc.

개인정보 문의 · z@2lab.ai

## 공유를 시작하면

zRelay는 전용 Wi-Fi를 열고 네트워크 상태를 확인해 노트북을 연결하고 인터넷 회선을 선택합니다. Android 11·12에서는 Wi-Fi 설정에 위치 권한이 필요하고, 이후 버전에서는 주변 기기 권한을 사용합니다. GPS 좌표를 읽거나 위치를 추정하지 않습니다. 알림으로 공유 상태를 표시합니다. 앱을 나가거나 화면을 잠근 뒤에도 공유가 계속될 수 있고, 중단된 연결을 복구할 수 있습니다. 앱이나 알림에서 공유 종료를 누르면 중지됩니다.

## 휴대폰 밖으로 전달되는 정보

주변 기기에는 Wi-Fi 이름이 보입니다. 전용망에 접속한 기기는 로컬 주소, 포트, 프록시 설정과 자신의 승인 상태를 조회할 수 있습니다. 자동 검색을 켜면 승인 전에도 서명된 세션 정보와 공개키를 요청할 수 있습니다. 공개키로 여러 세션에 걸쳐 같은 앱 설치를 식별할 수 있습니다. 개인키는 Android Keystore에 보관합니다. 승인된 기기는 자신의 연결 및 오류 건수를 확인할 수 있습니다.

승인된 로컬 IP 주소에서 프록시로 보낸 요청은 노트북 앱의 백그라운드 요청까지 중계됩니다. Android가 프록시로 받은 도메인을 조회하며, DNS 제공자와 통신망 사업자는 연결 정보를 볼 수 있습니다. 웹사이트는 요청과 인터넷 회선의 공인 IP 주소를 받습니다. 웹 연결 테스트를 선택하면 example.com이 열립니다. 각 사업자와 사이트의 보관 정책은 별도로 적용됩니다.

TCP·UDP와 ping을 허용하면 승인한 노트북에서 공인 서버의 모든 TCP·UDP 포트로 데이터를 보내고 휴대폰으로 ICMP Echo 응답을 확인할 수 있습니다. 휴대폰은 승인한 노트북에 동시 연결 한도와 여러 통신이 한 연결을 공유할 수 있는지 알립니다. 서버에 회선의 공인 IP가 전달됩니다. 중계 과정에서 별도로 암호화하지 않으므로 자체 암호화를 지원하는 앱을 사용하세요.

모든 앱을 켜면 Connect가 관리자 권한을 요청해 노트북의 경로와 Cloudflare DNS(1.1.1.1, 1.0.0.1)를 임시 설정합니다. 시스템 DNS 질의는 휴대폰을 거쳐 Cloudflare로 전달될 수 있습니다. 자체 DNS 설정이 있는 앱은 다른 제공자를 사용할 수 있습니다. 휴대폰에서 별도 Echo 요청으로 응답을 확인하며 원래 ping 본문은 노트북에 남습니다.

양쪽 기기가 지원하면 모든 앱 모드에서 UDP 출발지 포트와 IP 버전별로 임시 식별자를 휴대폰에 보냅니다. 휴대폰은 이 값으로 승인된 여러 목적지에 같은 소켓을 사용할 수 있습니다. 여러 서버에서 같은 출발지 포트가 보여 요청 간 연관성을 파악할 수 있습니다. 식별자는 로컬 연결 중에만 사용합니다.

zRelay는 목적지 이름을 메모리에서 처리하고 HTTPS 본문을 복호화하지 않습니다. 일반 HTTP를 켜면 주소, 쿠키, 헤더와 본문이 전송 경로에서 노출될 수 있습니다. 전용망의 설정 페이지는 HTTP를 쓰며 자동 검색은 UDP도 사용합니다. 전자서명은 발신자 확인용이며 내용을 암호화하지 않습니다. HTTPS를 권장합니다. 로컬 IP가 다른 기기에 재배정될 수 있으므로 신뢰하는 기기만 허용하세요.

## Mac의 선택형 네트워크 검사

메뉴 막대 앱은 Mac의 네트워크 인터페이스별 통신량과 Homebrew Tailscale의 로컬 상태를 읽습니다. 기기 선택 창을 열면 기기 이름과 Tailscale 주소를 조회합니다. ping을 시작하면 선택한 기기에 약 5초마다 ICMP 요청을 보내고 응답이 올 때마다 별도로 경로를 확인합니다. 이 요청은 Tailscale 중계 서버를 거칠 수 있습니다. 선택한 기기와 최근 측정값은 검사를 중지하거나 앱을 종료할 때까지 메모리에만 둡니다.

‘네트워크 및 ping 새로 고침’을 누르면 Google(www.gstatic.com)과 Cloudflare(cp.cloudflare.com)에 HTTPS HEAD 요청을 보냅니다. 앱을 시작할 때 ‘HTTPS 자동 확인’은 꺼져 있습니다. 켜면 약 30초마다 요청을 보냅니다. 두 업체는 각자의 정책에 따라 공인 IP 주소와 요청 정보를 받습니다. zRelay는 쿠키나 기기 목록을 보내지 않고 리디렉션을 따라가지 않으며 응답 본문을 저장하지 않습니다. zRelay 터널을 끊은 상태에서도 모바일 데이터를 사용할 수 있습니다.

## 보관 및 삭제

개발자는 이 통신을 위한 중계 서버를 운영하지 않습니다. zRelay에는 계정, 광고, 분석 기능이 없습니다. 데이터를 판매하지 않으며 방문 사이트나 통신 본문을 기록하지 않습니다. 로컬 주소, 승인 상태와 사용량은 공유 중 메모리에 둡니다. 발생 시각과 전원 상태를 포함한 최근 서비스 기록 10건은 새 기록으로 대체되거나 설정 → 화면 잠금 → 연결 기록에서 삭제할 때까지 휴대폰에 남습니다. 복사를 누르면 시스템 클립보드에 담깁니다.

모든 앱을 켜면 Mac의 Connect가 페어링한 휴대폰에 로컬 HTTP로 공개키와 서명을 보낼 수 있습니다. 공개키는 여러 세션에 걸쳐 같은 Mac을 식별할 수 있습니다. 개인키는 Mac에 보관합니다. 휴대폰에서 ‘이 Mac 기억’을 선택한 경우에만 재연결 자동 승인을 위해 전체 SHA-256 공개키 지문을 저장합니다. 휴대폰의 ‘기억한 Mac’에서 ‘잊기’를 누르면 지문을 삭제하고 현재 연결을 차단합니다. 해당 Mac을 식별한 상태에서 차단해도 지문이 삭제됩니다.

공유 동의 여부, 앱 설정, 저장한 Wi-Fi 이름, Android Keystore로 암호화한 비밀번호와 페어링 정보는 공유가 끝나도 보관합니다. 세션 복구용 표시도 앱 저장소에 남을 수 있습니다. Android에서 앱 데이터를 지우거나 앱을 삭제하면 휴대폰에 저장된 앱 데이터가 삭제됩니다. 노트북의 저장된 Wi-Fi는 별도로 삭제하세요. zRelay Connect를 사용했다면 프로그램을 종료하고 -forget 옵션으로 실행하면 저장된 휴대폰 공개키 지문을 지울 수 있습니다.
