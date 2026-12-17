# zRelay

**Bring your laptop browser back online when the building Wi-Fi goes down.**

Your Android phone hosts a private Wi-Fi network. A small helper recognizes the phone and opens an approval page in a separate Chrome or Edge window. Only that window uses the proxy by default. Your everyday browser and its network settings stay as you left them.

[**Download the private preview**](https://github.com/2lab-ai/zrelay/releases) · [Setup / 한국어 안내](docs/CONNECT.md) · [Manifesto](MANIFESTO.md) · [사용자 권리 선언](MANIFESTO.ko.md) · [MIT](LICENSE)

[![Build Android and desktop](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml/badge.svg?branch=main)](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml)

## Get connected

1. Before switching networks, sign in to GitHub with access to this private repository. Download the APK and the matching Connect helper for each laptop. Choose macOS arm64 for Apple silicon, macOS amd64 for Intel or Windows amd64 for x64. See [upgrading from an earlier preview](docs/CONNECT.md#upgrading-a-preview) if the APK signature changed.
2. On Android 11 or later, turn on mobile data, Wi-Fi and Location. Turn off the built-in hotspot and tap **Start Wi-Fi** in zRelay. Grant precise location on Android 11–12 or Nearby devices on Android 13+.
3. Run Connect. Join the displayed network from the laptop’s regular Wi-Fi menu. Tap **Show** on the phone for the password. Keep the connection even if it says “No internet”. Enter the phone’s separate 12-character pairing code in Connect once.
4. Match the IP on the page that opens automatically and tap **Allow** on the phone. Browse in that window. Approve each laptop again when you start a new sharing session.
5. **Save your work before disconnecting.** Connect closes its temporary window and removes the temporary profile on exit, loss of the local link or sustained loss of phone replies. See [connection recovery](docs/CONNECT.md#screen-lock-and-recovery).

For Korean choose **Settings → Language → 한국어 → Save** on the phone and run Connect with `-lang ko`. Without Connect, use the displayed local URL and PAC file or manual proxy settings. The phone cannot launch software on an unmanaged laptop by itself.

<p>
  <img src="docs/start.png" alt="Start Wi-Fi on the phone" width="28%">
  <img src="docs/active.png" alt="Temporary hotspot example with its password hidden" width="28%">
  <img src="docs/settings.png" alt="Language and automatic setup options" width="28%">
</p>

*Preview screens. The middle example uses the optional temporary hotspot. The default saved network starts with `DIRECT-`.*

## What you control

- Approve or revoke each IP independently. **No app-imposed device quota.** Android, Wi-Fi hardware and connection resources determine capacity. An IP can be reassigned. Only share the password with people you trust.
- **Keep the same Wi-Fi password.** On phones with Wi-Fi Direct, zRelay generates a network name and a password once per installation. The password is encrypted on the phone. Change it in **Settings → Private Wi-Fi**. Only the optional temporary Android hotspot requests fresh credentials each session.
- **Share with the screen off.** The default **Keep sharing when locked** setting uses extra battery during sharing. Android can still restrict background traffic. The app links to battery settings so you can choose whether to allow unrestricted use.
- Set the proxy port, HTTP and HTTPS availability, discovery, page opening, idle expiry, stop timer and session budget. Connection changes apply the next time you start sharing.
- With no budget specified there is no byte cap. Set a session allowance to pause web traffic across all clients while keeping the approval page available. Add 1 GB on the phone to resume. Allowance is reserved before writes, so failed writes can consume part of it. These are local estimates. Carrier billing and conditions still apply.
- No cloud account, root, custom certificate or permanent background installation. Pairing authenticates discovery replies with a pinned public key. Browsing still relies on Wi-Fi security and HTTPS. The phone grants access by session IP. It does not keep a browsing history.

## Where it fits

| Project | Best fit | How zRelay differs |
|---|---|---|
| [TetherFuseNet](https://github.com/pyamsoft/tetherfusenet) | Rootless Wi-Fi Direct and a client-configured HTTP proxy | Connect finds a paired phone and sets up a separate browser window. |
| [Relay](https://github.com/Mahdi-mortazavi/relay) | A full WireGuard tunnel including UDP for one Windows PC per session | Multiple Mac and Windows clients can share web access without a tunnel driver. |
| [hxmy proxy](https://github.com/wresource/hxmy-proxy) | SOCKS, PAC, detailed traffic rules and diagnostics | A shorter workflow for temporary use, session-only approval and a shared budget. |
| [ISP Picker](https://github.com/danialrp/isp-picker) | Pick Chrome’s network path on a Mac, including Android over ADB | Wireless setup on Mac and Windows with phone-side approval, no ADB. |

Comparison based on the linked project documentation on 2026-12-17. Full-device traffic, games, UDP, arbitrary destination ports, HTTP upgrades and chunked request bodies are outside zRelay’s scope. Use a system hotspot or a suitable tunnel when those are essential. The web proxy supports HTTP port 80 and HTTPS CONNECT port 443 and blocks private upstream addresses.

## Verify it

[Build from source](docs/BUILD.md) · [Benchmarks](docs/PERFORMANCE.md) · [Product scope](.prd/03-connect.md) · [Open tests](.prd/relay/loop.md)

Automated tests cover signed discovery across Java and Go, approval of 24 simulated IPs, session accounting, CONNECT, PAC, disconnects and recovery. These checks do not establish a real device count, carrier handling or a particular mobile speed. Please keep credentials and identifying network data out of issue reports.
