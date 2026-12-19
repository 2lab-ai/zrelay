<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>Use your Android phone’s internet from your laptop apps.</strong></p>
<p align="center">
  English · <a href="README.ko.md">한국어</a> &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases">Downloads</a> ·
  <a href="docs/CONNECT.md">Setup</a> · <a href="MANIFESTO.md">Manifesto</a> · <a href="LICENSE">MIT</a>
</p>

When office Wi-Fi drops, your laptop may still need SSH, a browser and a video call. **All apps** lets zRelay Connect send public TCP, UDP and ping traffic through your Android phone. You can keep using your usual apps without setting a proxy or mapping individual ports.

## Get connected

Install [zRelay.apk](https://github.com/2lab-ai/zrelay/releases) on an Android 11+ phone with internet access. The laptop can download Connect from the phone over local Wi-Fi, even when offline. No account, Android root or custom certificate is required.

1. **Start on the phone.** Turn on Wi-Fi and mobile data and turn off the system hotspot. On the zRelay home screen, enable **All apps** before tapping **Start Wi-Fi**. Review the sharing notice and grant Wi-Fi access.
2. **Join from the laptop.** Restore any proxy or PAC settings you changed for zRelay. Tap **Show** on the phone for the password. Stay connected if the laptop reports “No internet.” Open the full local `http://` address on the phone, including the port.
3. **Approve the laptop.** Match the laptop IP on both screens and tap **Allow** on the phone. Approve only trusted devices. An IP address can be reassigned.
4. **Get Connect.** [Download the ZIP](docs/PROXY-SETUP.md) on the setup page and verify its SHA-256 against the phone’s **Verify Connect download** screen. Extract it to a permanent local folder such as `~/Applications` on a Mac.

**Desktop app.** Open `zRelay.app` on macOS, `zRelay.exe` on Windows or `zrelay` on Linux. Select **Connect**. On a Mac, click **zRelay** in the menu bar. Enable **Tailscale compatibility** before connecting if you need it. You can also [install with Homebrew](docs/CONNECT.md#desktop-apps) using `brew install 2lab-ai/tap/zrelay` and launch with `zrelay`.

**[Automatic setup on Mac](docs/CONNECT.md#mac-wi-fi).** Open `zRelay.command`, choose **Set up automatically** and enter the phone’s 12-character pairing code on first use. Tap **Remember this Mac** on the phone. Compare both the IP and the separate Mac device code on the two screens. Tap **Remember and allow** only if both match.

When you rejoin the phone’s Wi-Fi with **All apps** on, Connect checks the paired phone’s signature and the phone verifies the Mac. Approve the macOS administrator prompt with Touch ID if offered or an administrator password. Never enter that password on a web page.

**Manual connection on any laptop.** Choose **Just once** on Mac or [run the executable without flags](docs/CONNECT.md#manual-connection) on any platform. Pair once, approve the laptop IP for each sharing session and allow administrator access for each connection. Keep Connect running.

Try a website or your usual SSH client. For automatic setup, reopen `zRelay.command` to reconnect or turn it off. For a terminal connection, type `r` then Enter to retry or `q` then Enter to exit. To end sharing, tap **Stop sharing** on the phone.

[Platform requirements](docs/CONNECT.md#all-apps) · [Check ping and Tailscale](docs/CONNECT.md#ping-and-tailscale) · [Browser demo](https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-en.mp4) · [Browser startup at login](docs/CONNECT.md#start-at-login)

## Choose what to share

| Mode | Scope |
|---|---|
| [All apps](docs/CONNECT.md#all-apps) | Temporarily routes outbound public IPv4 and IPv6 (`2000::/3`) TCP and UDP ports 1–65535 and ICMP Echo through the phone. Connect sets Cloudflare DNS (`1.1.1.1`, `1.0.0.1`). |
| [Web](docs/PROXY-SETUP.md#use-a-pac-url) · default | HTTPS on port 443. Plain HTTP on port 80 is optional. Use PAC, manual settings or [a separate browser window](docs/CONNECT.md#optional-browser-setup). |
| [Individual ports](docs/CONNECT.md#port-forwarding) | Map a local port to one public TCP or UDP service or request a single phone-side ping. No system routing changes. |

All apps uses a virtual network interface and adds no VPN encryption. Use HTTPS, SSH or other encrypted protocols. Ping requires a real Echo reply. Raw IP and traceroute are unsupported. [How the network path works](docs/HOW-IT-WORKS.md)

Allow or block laptops individually and check traffic by IP. Time and data limits apply to the session. Your phone and Wi-Fi hardware determine how many devices can join. Check your carrier account for billing and sharing allowances.

## Troubleshooting

| Symptom | First check |
|---|---|
| Approved, but a site fails | Open the local page. Compare [Requests, TCP and Reply](docs/CONNECT.md#web-traffic) before and after loading the site. |
| Wi-Fi disappears when the phone locks | Check **Settings → Screen lock → Connection history** and [test the local link separately](docs/CONNECT.md#test-with-the-screen-locked). |
| The password changes | Turn off **Use temporary Android hotspot** under **Private Wi-Fi**. |
| Large transfers are slow | Use **Settings → Proxy → Compare on this phone** for a [local test](docs/PERFORMANCE.md#check-your-phone) that uses no mobile data. |

## Development

The Android app uses Java, C and ARM64 assembly. The desktop helper uses Go. On a [configured Linux host](docs/BUILD.md), run `bash scripts/play-host.sh` to test the relay without signing or installing the app.

[Build the APK](docs/BUILD.md) · [Build an Android App Bundle](docs/PLAY-BUILD.md) · [Benchmarks](docs/PERFORMANCE.md) · [Related projects](docs/ALTERNATIVES.md) · [Report a bug](https://github.com/2lab-ai/zrelay/issues/new)

[Contributing](CONTRIBUTING.md) · [Report a vulnerability](SECURITY.md) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Privacy policy](PRIVACY.md)
