# Why a laptop can still reach the web through zRelay

[한국어](HOW-IT-WORKS.ko.md) · [Set up a laptop](CONNECT.md#first-connection) · [Troubleshooting](CONNECT.md#web-traffic)

Suppose a site opens on your phone while your laptop has lost internet access through the usual hotspot. **zRelay lets an Android app open the connection to the site on your browser’s behalf.** This can help if Android apps still have internet access and the ordinary hotspot path is unavailable. A successful page load tells you the connection worked. Only the carrier can confirm which allowance it charged.

## Who opens the connection?

| | Ordinary Android hotspot | zRelay in its default mode |
|---|---|---|
| Laptop | Opens a TCP connection to the website | Opens a TCP connection to the phone’s proxy |
| Phone | Forwards the laptop’s IP packets, using address translation for IPv4 | Accepts the local connection and opens a separate TCP connection to the website |
| Reach | Applications using the hotspot as their network | Proxy-aware apps reaching public HTTPS sites on port 443 |

Android documents [tethering and IPv4 address translation](https://source.android.com/docs/core/ota/modular-system/tethering). zRelay uses a [Wi-Fi Direct group](../app/src/main/java/ai/twolab/relay/DirectGroup.java) for the local link. Use the PAC URL or enter the proxy address manually. An approved laptop can [get Connect from the phone](PROXY-SETUP.md) over local Wi-Fi before it has internet access. With **Auto proxy discovery** enabled, Connect checks signed replies from the paired phone and [configures a separate browser window](../desktop/os_browser.go) on macOS, Windows or Linux. The local setup page uses HTTP. Forwarding plain HTTP to public sites on port 80 requires explicit opt-in. This web mode only handles proxy-aware traffic. For Git over SSH or applications that send UDP, use [Full tunnel](CONNECT.md#full-tunnel).

## One HTTPS page, two TCP connections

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

## What Full tunnel changes

With **Settings → Proxy → Full tunnel** enabled, every approved IP can reach public TCP and UDP ports. Connect’s `-full` mode creates a virtual network interface on the laptop and changes routes and DNS. The administrator must confirm the change. The phone verifies the laptop’s approval, and Connect checks signed discovery replies against the paired phone’s public key.

| Traffic | How it travels |
|---|---|
| TCP | [Connect](../desktop/tunnel_relay.go) opens an HTTP CONNECT stream to the phone for each destination. Public ports 1–65535 include SSH on 22. TLS and SSH remain end to end. The web HTTP switch does not block cleartext streams to port 80 in this mode. |
| UDP | After approval, Connect requests a session token over local HTTP. The [phone](../app/src/main/java/ai/twolab/relay/TunnelDatagrams.java) checks the sender and token before relaying datagrams to a public address and port. Replies return to the initiating flow. |
| DNS | The laptop’s configured resolver uses the tunnel. The default is [Cloudflare’s 1.1.1.1](https://developers.cloudflare.com/1.1.1.1/privacy/public-dns-resolver/). The `-dns` option accepts a different public IPv4 resolver. Applications can have separate DNS settings. |
| IPv4 ping | [Android](../app/src/main/java/ai/twolab/relay/AndroidTunnelUplink.java) sends a real ICMP echo request with a `SOCK_DGRAM` ping socket. Phone policy, mobile networks or the target can prevent a reply. Other ICMP operations are outside this mode. |

The relay rejects private internet destinations and provides no inbound port forwarding. A local network route on the laptop may still reach a local device directly. The tunnel depends on routing, available drivers and the phone’s upstream connection. A session token checks access without encrypting the payload. The private Wi-Fi link has no additional VPN encryption or guaranteed protection from traffic using another interface.

## Does it count against sharing data?

[SKT’s Best 109 with YouTube Premium](https://m.tworld.co.kr/product/callplan?prod_id=NA00009801) lists unlimited base data and a combined 100 GB allowance for sharing and tethering. Other sharing services can draw from the same allowance. A separate Android socket gives zRelay no control over network accounting. Plan terms still apply. Service after exhausting that allowance is unverified.

To check during ordinary use, keep your current setup and stay within your allowance.

1. Confirm **Phone route · Mobile data**. Record the time, T world’s sharing balance and the laptop’s **Down** and **Up** counters. Choose a quiet period with little other sharing activity.
2. Use the configured browser for a short task you already planned. Note how much both laptop counters increased. Use a single sharing session so the counters stay comparable.
3. Refresh T world after the task and again later. Check for other devices, delayed updates and rounding before interpreting a difference.

**Example only.** A display of 60 GB shared and 40 GB available describes a 100 GB pool. If available data later reads 39.98 GB, the displayed change is about 20 MB. That change alone cannot identify the app responsible. An unchanged balance also leaves room for rounding or reporting delays. zRelay measures bytes at the proxy. Its totals can differ from carrier totals. There is no need to run a large download or exhaust the plan to check.

## Large transfers

After the first 32 KiB or more in each direction, eligible transfers can use a kernel pipe between sockets. The ARM64 assembly loop moves batches without reading their contents into Java arrays. Android and its network drivers can still copy data internally. A session byte limit keeps the standard path so zRelay can check the remaining allowance before each write. This optimization has no control over carrier accounting. See [the data path and its limits](PERFORMANCE.md#data-path).
