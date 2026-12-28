# How laptop apps reach the internet through zRelay

[한국어](HOW-IT-WORKS.ko.md) · [Set up a laptop](CONNECT.md#first-connection) · [Troubleshooting](CONNECT.md#web-traffic)

The Android app opens internet connections for approved devices on its private Wi-Fi. **All apps** is on after installation or reset. It carries public TCP, UDP and ICMP Echo through Connect. A web proxy serves apps that use it. Only your carrier can confirm which allowance it charged.

## All apps

All apps enables discovery and extended access together. A saved opt-out survives updates. For private Wi-Fi, Android may ask you to leave the current network. Leave Wi-Fi on. zRelay checks the link and continues by itself.

**Mac menu.** The phone’s QR contains protected Wi-Fi credentials and, when discovery is ready, the phone’s public key fingerprint. After a camera scan, you confirm the network name. The Mac uses Location permission to verify that name without requesting coordinates. Connect checks the discovered phone against the QR identity. If already connected, you can [start at the approval request](CONNECT.md#approve-mac).

Connect signs a challenge with the Mac key. Compare the device code and IP on both screens before choosing **Allow once**. The phone signs its decision for this request, Mac key, session and IP. The menu requires a matching phone app. An earlier **Allow web**, the QR or an optional six-digit phone check cannot grant this access alone. Connect verifies approval before the administrator prompt and checks the connection again when starting the tunnel. The menu saves the phone identity only once the tunnel is ready.

**Manual pairing.** On Windows, Linux and the command line, enter the 12-character phone code on first pairing. Connect verifies the phone’s signed session, address, port and mode against the paired key. For All apps, Connect generates a temporary key each time you launch it. Match the Connect device code and laptop Wi-Fi IPv4 address on both screens, then tap **Allow once** on the phone. The phone cannot remember this temporary key.

[Automatic setup on Mac](CONNECT.md#mac-wi-fi) also lets the phone recognize a Mac between sessions. Pairing tells Connect which phone to trust. Checking **Remember this Mac** on the phone’s request saves a fingerprint of the Mac’s public key. The private key stays on the Mac. To request access again, Connect signs a fresh challenge with the session and local IP. The phone checks that signature before automatically approving the IP. The phone still checks each connection by IP, so block unused addresses. Use **Remembered Macs → Forget** to revoke access.

Connect creates a temporary virtual network interface (TUN) and configures routes for public IPv4 and IPv6 (`2000::/3`). The phone stays reachable over Wi-Fi. More specific routes can take precedence. The laptop uses Cloudflare DNS (`1.1.1.1` and `1.0.0.1`) for this connection. Cloudflare can see domain names sent to it. Apps may use their own resolver. Normal exit removes the temporary routes and DNS settings.

**A Mac asks for an administrator once.** That approval installs a network helper, and macOS starts it for each connection. On Windows and Linux, one prompt covers a session. On every system, the part of Connect with administrator rights stays ready when a tunnel is lost. It removes routes, DNS and the interface, then waits. It sets them up again only for the phone key that the connection was started with, and only after that phone has signed a new approval for this laptop. It ends when you disconnect or quit. With the terminal option `-mac-primary`, it ends with the tunnel, so reconnecting needs `r` and Enter.

When both devices support multiplexing, Connect shares up to four TCP connections over Wi-Fi among the laptop’s TCP and UDP streams. The phone opens a separate socket to the destination for each TCP stream. When both devices support UDP source sharing, traffic from the same laptop socket and IP family can share one phone socket on the same Wi-Fi connection and upstream network. The phone checks each destination and delivers replies only to the stream that contacted that address and port. If the approved phone does not advertise multiplexing, Connect uses individual tunnels.

All approved devices share a [connection limit](PERFORMANCE.md#capacity-and-memory) of 32,768 by default. The phone may lower it to fit its available file descriptors. Direct tunnels also have a ceiling of 192.

| Laptop traffic | What reaches the destination |
|---|---|
| TCP ports 1–65535 | The phone opens a TCP connection to the destination for each approved flow. Closing the sending side still allows data in the other direction. |
| UDP ports 1–65535 | Connect preserves message boundaries across the Wi-Fi link. The phone sends UDP to a fixed public address and port and accepts replies from that same endpoint. A lost Wi-Fi packet can delay later messages. |
| ICMP Echo | The phone sends its own probe. Only a matching response lets Connect return a reply to the laptop. The original identifier, sequence number and payload stay on the laptop. System ping time includes the local Wi-Fi link. |

The phone enforces device approval, public destination checks and session limits. All apps includes TCP ports 80 and 443 regardless of web proxy settings. No VPN encryption is added. Use encrypted protocols such as TLS or SSH. Private destinations, inbound port opening, raw IP forwarding and traceroute are unsupported.

## Who opens a web proxy connection?

| | Ordinary Android hotspot | zRelay web proxy |
|---|---|---|
| Laptop | Opens a TCP connection to the website | Opens a TCP connection to the phone’s proxy |
| Phone | Forwards the laptop’s IP packets, using address translation for IPv4 | Accepts the local connection and opens a separate TCP connection to the website |
| Reach | Applications using the hotspot as their network | Apps using the proxy for public HTTP on port 80 and HTTPS on port 443 |

For [another phone](PROXY-SETUP.md#another-phone), scan the code of the sharing phone, set the Wi-Fi proxy and open a website. Match the IP on the sharing phone and tap **Allow web**. This approval stays limited to the web even when All apps is on.

Android documents [tethering and IPv4 address translation](https://source.android.com/docs/core/ota/modular-system/tethering). zRelay uses a [Wi-Fi Direct group](../app/src/main/java/ai/twolab/relay/DirectGroup.java) for the local link. Use the PAC URL or enter the proxy address manually. An approved laptop can [get Connect from the phone](PROXY-SETUP.md) over local Wi-Fi before it has internet access. With **Auto proxy discovery** enabled and **TCP, UDP and ping** off, command-line Connect checks signed replies from the paired phone and [configures a separate browser window](../desktop/os_browser.go) on macOS, Windows or Linux. The local setup page uses HTTP. On fresh setup, the sharing notice covers HTTP on port 80 and HTTPS on port 443. You can turn off plain HTTP under **Settings → Advanced**. [Manual port forwarding](CONNECT.md#port-forwarding) requires a separate all-ports approval with discovery off. PAC alone cannot route arbitrary app traffic.

## One HTTPS page through the web proxy

```mermaid
sequenceDiagram
    participant B as Laptop browser
    participant P as zRelay on phone
    participant N as Android network
    participant W as Website
    B->>P: CONNECT example.com:443
    P->>P: Check laptop approval and limits
    P->>N: Resolve name on default network
    N-->>P: Candidate addresses
    P->>W: Open TCP to a permitted address
    alt TCP established
        P-->>B: 200 Connection Established
        B->>W: TLS through the tunnel
        W-->>B: Encrypted response through the tunnel
    else No connection
        P-->>B: 502 Bad Gateway
    end
```

[RelayService](../app/src/main/java/ai/twolab/relay/RelayService.java) asks Android for the app’s [default network](https://developer.android.com/reference/android/net/ConnectivityManager#getActiveNetwork()). It uses that same [Network](https://developer.android.com/reference/android/net/Network) for DNS and the outbound socket. This can be mobile data, Wi-Fi or a VPN. [Upstream](../app/src/main/java/ai/twolab/relay/Upstream.java) checks each address. When both IPv4 and IPv6 are available and the first TCP handshake is still pending after 225 ms, the phone can try the other family in parallel. Only the winning socket carries application data.

[LocalProxy](../app/src/main/java/ai/twolab/relay/LocalProxy.java) implements [HTTP CONNECT, RFC 9110 §9.3.6](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6). The proxy sees the requested host and port. Once the tunnel opens, the browser verifies the website’s certificate and zRelay copies encrypted bytes in both directions. Plain HTTP lacks this protection.

**Approved** means the phone authorized the laptop. **CONNECT 200** means the tunnel opened. The website’s HTTP status comes later. A **CONNECT 502** can point to a failed DNS lookup, no permitted address or a failed outbound connection. Check the laptop’s [request counters](CONNECT.md#web-traffic) to distinguish these cases.

## Does it count against sharing data?

[SKT’s Best 109 with YouTube Premium](https://m.tworld.co.kr/product/callplan?prod_id=NA00009801) lists unlimited base data and a combined 100 GB allowance for sharing and tethering. Other sharing services can draw from the same allowance. A separate Android socket gives zRelay no control over network accounting. Plan terms still apply. Service after exhausting that allowance is unverified.

To check during ordinary use, keep your current setup and stay within your allowance.

1. Check that the phone shows **Mobile data** under **Sharing**. Record the time, T world’s sharing balance and the laptop’s **Down** and **Up** counters. They appear when you tap the laptop on the phone. Choose a quiet period with little other sharing activity.
2. Use the configured browser for a short task you already planned. Note how much both laptop counters increased. Use a single sharing session so the counters stay comparable.
3. Refresh T world after the task and again later. Check for other devices, delayed updates and rounding before interpreting a difference.

**Example only.** A display of 60 GB shared and 40 GB available describes a 100 GB pool. If available data later reads 39.98 GB, the displayed change is about 20 MB. That change alone cannot identify the app responsible. An unchanged balance also leaves room for rounding or reporting delays. zRelay measures bytes at the proxy. Its totals can differ from carrier totals. There is no need to run a large download or exhaust the plan to check.

## Large transfers

Multiplexed All apps streams do not use kernel pipes. For direct transfers, eligible connections can use a kernel pipe after the first 32 KiB or more in each direction. The ARM64 assembly loop moves batches without reading their contents into Java arrays. Android and its network drivers can still copy data internally. A session byte limit keeps the standard path so zRelay can check the remaining allowance before each write. This optimization has no control over carrier accounting. See [the data path and its limits](PERFORMANCE.md#data-path).
