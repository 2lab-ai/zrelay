# zRelay Privacy Policy

Developer · 2lab.ai Inc.

Privacy inquiries · z@2lab.ai

## When you start sharing

zRelay opens a private Wi-Fi network. It uses Wi-Fi and network state to connect laptops and choose an internet connection. Android 11 and 12 require location permission for Wi-Fi setup. Later versions use Nearby devices. zRelay does not read your GPS coordinates or infer your location. Notifications show sharing status. A session can continue in the background and while locked, and may reconnect after an interruption. Use Stop sharing in the app or notification to end it.

## What leaves your phone

Nearby devices can see the network name. Devices on the private network can request setup details, including local addresses, port, proxy settings and their own approval status. Optional discovery also returns a signed session identifier and a public key that can identify this installation across sessions, even before approval. The private key stays in Android Keystore. An approved address can read its own connection and error counts.

Approved laptops can download zRelay Connect from the phone over local HTTP. The setup page suggests an operating system in the browser. The ZIP and its checksum come from the installed app. The desktop program runs only if you start it on the laptop.

The proxy forwards traffic from approved local IP addresses, including requests made by laptop apps in the background. In web mode, Android resolves destination names sent to the proxy. DNS providers and network operators may observe connection details. Sites receive requests and the internet connection’s public IP address. The optional web test opens example.com. Those providers and sites apply their own retention policies.

zRelay handles destination names in memory and relays HTTPS without decrypting the content. Plain HTTP, if enabled, can expose URLs, cookies, headers and content to others on the path. Local setup uses HTTP and discovery can use UDP. Signatures verify origin but do not encrypt messages. Prefer HTTPS and only admit trusted devices. Local addresses can be reassigned.

## Optional full tunnel

Full tunnel is off by default. Enabling it turns on discovery and allows any approved laptop to reach public destinations on TCP and UDP ports, including ports used by unencrypted services. The separate web HTTP setting does not block those connections. The phone handles destination addresses, ports, data and supported IPv4 ping requests. Public services see the phone network’s public address.

When you run Connect with -full, it changes laptop routes and DNS with administrator privileges. Traffic routed through the tunnel can include background apps. The default DNS resolver is Cloudflare at 1.1.1.1. Use -dns with another public IPv4 address to change it. The resolver can receive queried domain names and the public address of your connection. Its privacy and retention policies apply. Apps with their own DNS settings can use a different resolver.

The local connection uses private Wi-Fi. Pairing verifies the phone and a session token authorizes datagrams. These checks do not add VPN encryption. Use HTTPS, SSH or another encrypted protocol for sensitive data. Quit Connect normally to restore settings and check routes and DNS after an interruption.

## Storage and deletion

The developer runs no relay server for this traffic. zRelay has no user accounts, ads or analytics, does not sell data and does not save visited sites or message bodies. Local addresses, approvals and usage counts are kept in memory for the session. The last ten service events, including times and power status, stay on the phone until replaced or cleared under Settings → Screen lock → Connection history. Copy places this history on the system clipboard.

The app keeps your sharing notice choice and settings, the saved Wi-Fi name, a password encrypted using Android Keystore and any pairing identity across sessions. Android app storage can also hold a restart marker. Clear app storage or uninstall to remove local app data. Separately forget the Wi-Fi network on the laptop. If using zRelay Connect, quit it and run it with -forget from the same laptop account to remove its saved phone fingerprint. Administrator and regular accounts can have separate settings. Delete downloaded ZIPs and extracted files separately.

---

# zRelay 개인정보 처리방침

개발자 · 2lab.ai Inc.

개인정보 문의 · z@2lab.ai

## 공유를 시작하면

zRelay는 전용 Wi-Fi를 열고 네트워크 상태를 확인해 노트북을 연결하고 인터넷 회선을 선택합니다. Android 11·12에서는 Wi-Fi 설정에 위치 권한이 필요하고, 이후 버전에서는 주변 기기 권한을 사용합니다. GPS 좌표를 읽거나 위치를 추정하지 않습니다. 알림으로 공유 상태를 표시합니다. 앱을 나가거나 화면을 잠근 뒤에도 공유가 계속될 수 있고, 중단된 연결을 복구할 수 있습니다. 앱이나 알림에서 공유 종료를 누르면 중지됩니다.

## 휴대폰 밖으로 전달되는 정보

주변 기기에는 Wi-Fi 이름이 보입니다. 전용망에 접속한 기기는 로컬 주소, 포트, 프록시 설정과 자신의 승인 상태를 조회할 수 있습니다. 자동 검색을 켜면 승인 전에도 서명된 세션 정보와 공개키를 요청할 수 있습니다. 공개키로 여러 세션에 걸쳐 같은 앱 설치를 식별할 수 있습니다. 개인키는 Android Keystore에 보관합니다. 승인된 기기는 자신의 연결 및 오류 건수를 확인할 수 있습니다.

승인된 노트북은 로컬 HTTP를 통해 휴대폰에서 zRelay Connect를 받을 수 있습니다. 안내 페이지는 브라우저에서 운영체제를 추정해 표시합니다. ZIP과 체크섬은 휴대폰에 설치된 앱에서 제공하며 노트북용 프로그램은 사용자가 노트북에서 실행할 때만 작동합니다.

승인된 로컬 IP 주소에서 프록시로 보낸 요청은 노트북 앱의 백그라운드 요청까지 중계됩니다. 웹 모드에서는 Android가 프록시에 전달된 목적지 도메인을 조회합니다. DNS 제공자와 통신망 사업자는 연결 정보를 볼 수 있습니다. 웹사이트는 요청과 인터넷 회선의 공인 IP 주소를 받습니다. 웹 연결 테스트를 선택하면 example.com이 열립니다. 각 사업자와 사이트의 보관 정책은 별도로 적용됩니다.

zRelay는 목적지 이름을 메모리에서 처리하고 HTTPS 본문을 복호화하지 않습니다. 일반 HTTP를 켜면 주소, 쿠키, 헤더와 본문이 전송 경로에서 노출될 수 있습니다. 전용망의 설정 페이지는 HTTP를 쓰며 자동 검색은 UDP도 사용합니다. 전자서명은 발신자 확인용이며 내용을 암호화하지 않습니다. HTTPS를 권장합니다. 로컬 IP가 다른 기기에 재배정될 수 있으므로 신뢰하는 기기만 허용하세요.

## 전체 터널을 켜면

전체 터널은 기본으로 꺼져 있습니다. 켜면 자동 검색도 켜지며 승인된 모든 노트북이 공개 인터넷의 TCP·UDP 포트에 연결할 수 있습니다. 암호화되지 않은 서비스도 포함됩니다. 웹용 HTTP 설정을 꺼도 이러한 연결은 차단되지 않습니다. 휴대폰은 목적지 주소, 포트, 통신 내용과 지원되는 IPv4 핑 요청을 처리합니다. 외부 서비스에는 휴대폰 회선의 공인 주소가 표시됩니다.

노트북에서 Connect를 -full 옵션으로 실행하면 관리자 권한으로 경로와 DNS 설정을 변경합니다. 터널을 지나는 트래픽에는 백그라운드 앱의 통신도 포함될 수 있습니다. 기본 DNS는 Cloudflare의 1.1.1.1입니다. -dns 뒤에 다른 공인 IPv4 주소를 입력하면 변경할 수 있습니다. DNS 제공자는 조회하는 도메인과 회선의 공인 주소를 받을 수 있으며 해당 사업자의 개인정보 처리 및 보관 정책이 적용됩니다. 자체 DNS 설정을 쓰는 앱은 다른 서버를 사용할 수 있습니다.

노트북과 휴대폰은 전용 Wi-Fi로 연결됩니다. 페어링으로 휴대폰을 확인하고 세션 토큰으로 데이터그램을 인증합니다. 이 과정에서 VPN 암호화가 추가되지는 않습니다. 민감한 정보는 HTTPS나 SSH 같은 암호화된 통신 방식으로 전송하세요. 설정을 복원하려면 Connect를 정상 종료하고, 비정상 종료 후에는 경로와 DNS를 확인하세요.

## 보관 및 삭제

개발자는 이 통신을 위한 중계 서버를 운영하지 않습니다. zRelay에는 계정, 광고, 분석 기능이 없습니다. 데이터를 판매하지 않으며 방문 사이트나 통신 본문을 기록하지 않습니다. 로컬 주소, 승인 상태와 사용량은 공유 중 메모리에 둡니다. 발생 시각과 전원 상태를 포함한 최근 서비스 기록 10건은 새 기록으로 대체되거나 설정 → 화면 잠금 → 연결 기록에서 삭제할 때까지 휴대폰에 남습니다. 복사를 누르면 시스템 클립보드에 담깁니다.

공유 동의 여부, 앱 설정, 저장한 Wi-Fi 이름, Android Keystore로 암호화한 비밀번호와 페어링 정보는 공유가 끝나도 보관합니다. 세션 복구용 표시도 앱 저장소에 남을 수 있습니다. Android에서 앱 데이터를 지우거나 앱을 삭제하면 휴대폰에 저장된 앱 데이터가 삭제됩니다. 노트북의 저장된 Wi-Fi는 별도로 삭제하세요. zRelay Connect를 썼다면 프로그램을 종료하고 같은 노트북 계정에서 -forget 옵션으로 실행해 저장한 휴대폰 공개 키 지문을 지우세요. 관리자 계정과 일반 계정의 설정은 별도로 저장될 수 있습니다. 받은 ZIP과 압축을 푼 파일은 따로 삭제하세요.
