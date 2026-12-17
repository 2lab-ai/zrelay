# zRelay

**Bring your laptop browser back online when the building Wi-Fi goes down.**

Your Android phone hosts a private Wi-Fi network. A small helper recognizes the phone and opens an approval page in a separate Chrome or Edge window. Only that window uses the proxy by default. Your everyday browser and its network settings stay as you left them.

[**Download the private preview**](https://github.com/2lab-ai/zrelay/releases) · [Setup / 한국어 안내](docs/CONNECT.md) · [Manifesto](MANIFESTO.md) · [사용자 권리 선언](MANIFESTO.ko.md) · [MIT](LICENSE)

[![Build Android and desktop](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml/badge.svg?branch=main)](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml)

**Updating from previews 1–3?** Save the network name and password before removing the old app. Preview 4 introduces [a stable signing identity](docs/BUILD.md#signing). This switch requires a one-time reinstall and pairing reset.

**Approved but sites fail?** In preview 5, reopen the setup page and check the [web request counters](docs/CONNECT.md#web-traffic). Install over the official preview 4. The preview 4 desktop helper remains compatible.

## Get connected

1. Before switching networks, sign in to GitHub with access to this private repository. Download the APK and the matching Connect helper for each laptop. Choose macOS arm64 for Apple silicon, macOS amd64 for Intel or Windows amd64 for x64. See [upgrading from an earlier preview](docs/CONNECT.md#upgrading-a-preview) if the APK signature changed.
2. On Android 11 or later, turn on mobile data, Wi-Fi and Location. Turn off the built-in hotspot and tap **Start Wi-Fi** in zRelay. Grant precise location on Android 11–12 or Nearby devices on Android 13+.
3. Run Connect. Join the displayed network from the laptop’s regular Wi-Fi menu. Tap **Show** on the phone for the password. Keep the connection even if it says “No internet”. Enter the phone’s separate 12-character pairing code in Connect once.
4. Match the IP on the page that opens automatically and tap **Allow** on the phone. Browse in that window. Approve each laptop again when you start a new sharing session.
5. Optional on macOS and Windows. After pairing, run `./zRelay-Connect -autostart enable` on Mac or `.\zRelay-Connect.exe -autostart enable` in PowerShell. From your next login, Connect watches for your paired phone automatically. Keep the helper in place. [Manage login and reconnection](docs/CONNECT.md#start-at-login).
6. **Save your work before disconnecting.** Connect closes its temporary window and removes the temporary profile on exit, loss of the local link or sustained loss of phone replies. See [connection recovery](docs/CONNECT.md#screen-lock-and-recovery).

The app and helper start in English. For Korean choose **Settings → Language → 한국어 → Save** on the phone and run Connect with `-lang ko`. Without Connect, use the displayed local URL and PAC file or manual proxy settings. The phone cannot launch software on an unmanaged laptop by itself.

<p>
  <img src="docs/start.png" alt="Start Wi-Fi on the phone" width="28%">
  <img src="docs/active.png" alt="Temporary hotspot example with its password hidden" width="28%">
  <img src="docs/settings.png" alt="Language and automatic setup options" width="28%">
</p>

*Preview screens. The middle example uses the optional temporary hotspot. The default saved network starts with `DIRECT-`.*

## What you control

- Approve or revoke each IP independently. **No app-imposed device quota.** Android, Wi-Fi hardware and connection resources determine capacity. An IP can be reassigned. Only share the password with people you trust.
- **Keep the same Wi-Fi password.** On phones with Wi-Fi Direct, zRelay generates a network name and a password once per installation. The password is encrypted on the phone. Change it in **Settings → Private Wi-Fi**. Only the optional temporary Android hotspot requests fresh credentials each session.
- **Share with the screen off.** **Keep sharing when locked** is on by default and uses extra battery. Removing the app from Recents leaves sharing active. Use **Stop sharing** in the app or notification to end it. Android can still restrict background traffic. See [recovery and power settings](docs/CONNECT.md#screen-lock-and-recovery).
- Set the port, HTTP and HTTPS availability, discovery, page opening, approval expiry, stop timer and session budget. The idle approval timeout defaults to 0 (off) on new installs. If an older setting is still active, enter 0 to disable it. Connection changes apply the next time you start sharing.
- **TCP capacity** applies to all devices combined. The default is 128 simultaneous forwarded connections, adjustable from 16 to 192. A single browser can open many connections. A higher setting can use more memory and battery.
- With no budget specified there is no byte cap. Set a session allowance to pause web traffic across all clients while keeping the approval page available. Add 1 GB on the phone to resume. Allowance is reserved before writes, so failed writes can consume part of it. These are local estimates. Carrier billing and conditions still apply.
- Sharing requires no cloud account, root access or custom certificate. Starting Connect at login is opt-in for the current user. Pairing authenticates discovery replies with a pinned public key. Browsing still relies on Wi-Fi security and HTTPS. The phone grants access by session IP. It does not keep a browsing history.

## Where it fits

| Project | Best fit | How zRelay differs |
|---|---|---|
| [TetherFuseNet](https://github.com/pyamsoft/tetherfusenet) | Rootless Wi-Fi Direct and a client-configured HTTP proxy | Connect finds a paired phone and sets up a separate browser window. |
| [Relay](https://github.com/Mahdi-mortazavi/relay) | A full WireGuard tunnel including UDP for one Windows PC per session | Multiple Mac and Windows clients can share web access without a tunnel driver. |
| [hxmy proxy](https://github.com/wresource/hxmy-proxy) | SOCKS, PAC, detailed traffic rules and diagnostics | A shorter workflow for temporary use, session-only approval and a shared budget. |
| [ISP Picker](https://github.com/danialrp/isp-picker) | Pick Chrome’s network path on a Mac, including Android over ADB | Wireless setup on Mac and Windows with phone-side approval, no ADB. |

Comparison based on the linked project documentation on 2026-12-17. Full-device traffic, games, UDP, arbitrary destination ports, HTTP upgrades and chunked request bodies are outside zRelay’s scope. Use a system hotspot or a suitable tunnel when those are essential. The web proxy supports HTTP port 80 and HTTPS CONNECT port 443 and blocks private upstream addresses.

## Verify it

After pairing, run `./zRelay-Connect -check 2m` on macOS or `.\zRelay-Connect.exe -check 2m` in PowerShell. Lock the phone when prompted. This checks local Wi-Fi replies only. For one optional speed sample, append `-check-url https://example.com/file.bin` with your own public file URL. **Mobile data may apply** (up to 8 MiB of content plus overhead). [Read the results](docs/CONNECT.md#test-with-the-screen-locked).

페어링 후 위 명령에 `-lang ko`를 붙이고 안내에 따라 휴대폰을 잠그세요. `-check 2m`은 2분간 로컬 연결만 확인합니다. `-check-url`에 공개 HTTPS 파일 주소를 지정하면 한 번 속도를 측정하며 **본문 최대 8 MiB와 추가 통신량에 데이터 요금이 발생할 수 있습니다.** [화면 잠금 진단 안내](docs/CONNECT.md#화면-잠금-진단)

[Build from source](docs/BUILD.md) · [Benchmarks](docs/PERFORMANCE.md) · [Product scope](.prd/01-spec.md) · [Continuity and updates](.prd/04-continuity.md) · [Open tests](.prd/relay/loop.md)

Automated tests cover signed discovery across Java and Go, approval of 24 simulated IPs, session accounting, CONNECT, PAC, disconnects and recovery. These checks do not establish a real device count, carrier handling or a particular mobile speed. Please keep credentials and identifying network data out of issue reports.
