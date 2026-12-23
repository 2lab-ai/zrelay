# Security

## Report a vulnerability privately

Open **Security → Advisories → Report a vulnerability** in this repository. If the button is unavailable, open an issue asking for a private reporting channel. Keep all technical details private until a maintainer responds.

Include the affected component, version or commit, device and OS, required access, reproduction steps and observed impact. Test only on devices and networks you control. Use a minimal, synthetic example and redact any credentials, pairing details, traffic contents and personal data.

We welcome reports about the Android app, the local setup page, the native code, zRelay Connect and the build process.

## What the phone trusts

### Private Wi-Fi and web access

- Compare the local IP on both screens before approving a device. Android can reassign addresses. Block unused addresses and stop sharing when finished.
- Both Wi-Fi QR codes contain the network name and password. The code for another phone uses the standard format. When discovery is ready, the code for a laptop also contains the phone’s public key fingerprint. The Mac app scans locally without saving camera frames and uses Location Services to verify the Wi-Fi name without requesting coordinates. Show QR codes only to trusted devices. A scan can join Wi-Fi but cannot grant forwarding or set up a proxy.
- On the receiving phone, set a manual proxy or PAC URL for that Wi-Fi. **Allow web** grants access to the matching IP for this session through proxy-aware apps. It allows only the enabled web protocols on public hosts. The grant excludes arbitrary TCP tunnels, UDP, ICMP and multiplexing. The sharing phone enforces blocks, idle expiry and the session data limit.
- New and reset settings enable plain HTTP on port 80 and HTTPS via CONNECT on port 443 after consent. zRelay tunnels HTTPS without intercepting TLS. DNS providers can see destination names. The setup page uses local HTTP. Plain HTTP can expose requests and responses. Turn it off under **Settings → Advanced** for HTTPS-only web access.
- **Keep the screen on, dimmed** also keeps the phone unlocked while it shares. Leave it off when others can reach the phone.
- The receiving device may save its proxy or PAC URL. Restore its previous proxy settings when finished, and forget the Wi-Fi network if you no longer need it. Change any exposed credential before restarting.

### Laptop access

- For [automatic setup on Mac](docs/CONNECT.md#mac-wi-fi), match the Mac device code and IP on both devices before checking **Remember this Mac** and tapping **Remember and allow**. The phone saves the Mac’s public key fingerprint and can approve its IP in a new session after checking a fresh signature. Keep the private key on the Mac. Use **Remembered Macs → Forget** if the Mac is lost or the key is exposed. Disabling startup on the Mac alone leaves the phone’s registration intact. Enter administrator credentials only in the expected macOS system prompt.
- Optional discovery exposes the phone’s installation public key on the private network before approval. On Windows, Linux and in a terminal, verify the phone’s manual code on first pairing. For **All apps**, Connect verifies the pinned phone identity and requests approval with a temporary key held in memory until the process exits. Match the device code and IP and choose **Allow once**. Reserve **Remember this Mac** for a trusted Mac using its persistent key.
- With discovery off and **TCP, UDP and ping** enabled, **Manual laptop access** grants the matching IP all public TCP and UDP ports and ICMP Echo after a separate confirmation. For another phone, use **Allow web**.
- **All apps** asks for administrator access on a paired laptop to create a temporary network interface, routes and Cloudflare DNS settings. One prompt covers the session. The part with administrator rights stays until you disconnect or quit, and accepts only the phone key that the prompt was opened for. Only approve a verified copy of Connect. The relay adds no encryption. Local and more specific routes, including those of other VPNs, can take precedence. If sharing stops, applications can resume using other available networks.
- Approved laptops can download Connect over local HTTP. Compare the ZIP’s SHA-256 with **Verify Connect download** in the installed phone app or with the matching release through an independent, trusted channel. A checksum from the same page cannot authenticate the download. Keep OS security protections on and use the [PAC URL](docs/PROXY-SETUP.md#use-a-pac-url) if you cannot verify the ZIP.

### 기기 승인과 보안

- 두 QR에는 전용 Wi-Fi 이름과 암호가 들어 있습니다. 자동 검색이 준비되면 노트북용 QR에 휴대폰 공개키 지문도 들어갑니다. Mac 앱은 카메라 영상을 저장하지 않고 Wi-Fi 이름 확인에만 위치 서비스 권한을 사용합니다. 좌표는 요청하지 않습니다. 신뢰하는 기기에만 QR을 보여 주세요. 스캔으로 Wi-Fi에 연결할 수 있지만 인터넷 사용 승인과 프록시 설정은 별도입니다.
- **화면을 켠 채 어둡게**를 켜면 공유하는 동안 휴대폰도 잠기지 않습니다. 다른 사람이 휴대폰을 만질 수 있는 곳에서는 꺼 두세요.
- 다른 휴대폰에서 해당 Wi-Fi의 프록시를 수동으로 설정하거나 PAC 주소를 입력하세요. IP를 대조하고 **웹 승인**을 누르면 이번 공유에서 프록시를 사용하는 앱에만 웹을 허용합니다. 임의 포트 터널, UDP, ICMP, 다중화는 허용되지 않습니다. 차단, 미사용 시 승인 만료와 데이터 한도는 공유하는 휴대폰에서 관리합니다.
- 처음 설치하거나 설정을 초기화한 뒤 공유에 동의하면 일반 HTTP 80번과 HTTPS CONNECT 443번이 기본으로 켜집니다. zRelay는 TLS를 가로채거나 복호화하지 않습니다. 일반 HTTP는 요청과 응답이 노출될 수 있어 **설정 → 고급**에서 끌 수 있습니다. 공유가 끝나면 받는 기기의 프록시나 PAC 설정을 원래대로 복원하세요.
- 관리자 권한은 한 번 허용하면 연결을 해제하거나 종료할 때까지 유지되며, 권한 창을 열 때 확인한 휴대폰 키만 받아들입니다. 검증한 Connect만 허용하세요.
- Windows·Linux·터미널의 ‘모든 앱’ 연결은 등록된 휴대폰을 확인한 후 Connect를 실행하는 동안만 임시 키를 사용합니다. 기기 코드와 IP를 대조한 뒤 **한 번 승인**을 누르세요. **이 Mac 기억**은 같은 키를 계속 사용하는 신뢰할 수 있는 Mac에만 사용하세요. 자동 검색을 끄고 **TCP·UDP와 ping**을 켠 경우 **노트북 수동 승인**으로 해당 IP의 모든 공인 TCP·UDP 포트와 ICMP Echo를 별도로 허용할 수 있습니다.

For details, see [how traffic flows](docs/HOW-IT-WORKS.md) and [how to check downloads](docs/BUILD.md#signing).
