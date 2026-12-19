<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>Use your Android phone’s internet on macOS, Windows or Linux.</strong></p>
<p align="center">
  English · <a href="README.ko.md">한국어</a> &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases/latest">Downloads</a> ·
  <a href="docs/CONNECT.md">Setup</a> · <a href="MANIFESTO.md">Manifesto</a> · <a href="LICENSE">MIT</a>
</p>

zRelay creates a private Wi-Fi network on an Android 11+ phone. Turn on **All apps** and run zRelay Connect on your laptop to use SSH, video calls, web browsing and ping without configuring a proxy per app. The phone needs no root access or custom certificate.

For web access alone, you can skip the desktop app and [use a PAC URL](docs/PROXY-SETUP.md#use-a-pac-url).

## Install

**Phone** · Install `zRelay.apk` from the [latest release](https://github.com/2lab-ai/zrelay/releases/latest). The APK includes desktop downloads for all three operating systems.

**Laptop with Homebrew** · Install before switching Wi-Fi. The [Homebrew formula](https://github.com/2lab-ai/homebrew-tap/blob/master/Formula/zrelay.rb) downloads the ZIP for your system from GitHub Releases and verifies its SHA-256 checksum. No GitHub sign-in is required.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

Run `zrelay` to reopen the app. The command-line client is `zrelay-connect`. On Windows, run Homebrew in WSL 2 with Windows executable interoperability enabled, or use the Windows ZIP directly.

**Install from ZIP** · If you already have the ZIP from GitHub Releases, skip to step 3. Otherwise [download it from the phone](docs/PROXY-SETUP.md#download-connect-from-the-phone) over local Wi-Fi.

1. For an offline download, [start sharing and join Wi-Fi](#get-connected) first. Enter the full address under **Open on your laptop** in the laptop browser, including `http://` and the port.
2. Match **Laptop IP** on the page with the phone’s request. Tap **Allow** on the phone and download the ZIP for your OS and CPU.
3. Compare its SHA-256 with **Verify Connect download** on the phone or the matching GitHub release. Extract the entire folder.

| Platform | Open from ZIP | Where to find the app |
|---|---|---|
| macOS 12+ | `zRelay.app` | Click **zRelay** in the top menu bar for status, connection controls and Tailscale diagnostics. |
| Windows 10 version 2004+ | `zRelay.exe` | Minimize to the notification area. Click the icon to reopen. Keep `wintun.dll` beside the executables. |
| Linux | `zrelay` | Open the GTK 3.24+ window in a desktop session. See [Linux network requirements](docs/CONNECT.md#manual-connection). |

Choose `arm64` for Apple silicon and other ARM64 devices, `amd64` for Intel or AMD x64. The Mac app is ad-hoc signed without Apple notarization. The Windows app has no publisher signature.

## Get connected

1. **Start sharing.** Turn on Wi-Fi and mobile data on the phone and turn off its system hotspot. In zRelay, enable **All apps** before tapping **Start Wi-Fi**. Review the sharing notice and grant the requested Wi-Fi permissions.
2. **Join the phone’s Wi-Fi.** Tap **Show** for the password. Stay connected if the laptop reports “No internet.” Restore any proxy or PAC settings you changed for zRelay.
3. **Open zRelay on the laptop.** You can skip the browser if the app is installed. On Mac, enable [Tailscale compatibility](#tailscale-on-mac) first if needed. Select **Connect** and enter the phone’s 12-character pairing code on first use.
4. **Approve the laptop.** If approval is pending, compare the laptop’s Wi-Fi IPv4 address with the request under **Devices** on the phone. Tap **Allow** only for a match. The **Phone** field in the desktop app shows the phone’s address. Approve the temporary route and DNS changes in the laptop’s system prompt.

Keep the app running. Select **Disconnect** to restore network settings, then tap **Stop sharing** on the phone.

**Mac network status** · The menu bar shows the relay, internet (globe), Tailscale (T) and current download and upload rates. ✓ means connected, × means unavailable or off, ! needs attention and ? is unknown. Open the menu to see both check times or select **Check internet and Tailscale now**. Turn off **Check internet automatically** to stop periodic HTTPS requests to Google and Cloudflare.

**Slow Tailscale peer** · Select **Ping a Tailscale device…** and enter the other device’s Tailscale IPv4 address. In All apps mode, compare the phone response with the peer’s TSMP time. Try **Quick repair · UDP** and repeat the check before using **Reconnect all apps**. Repair resets UDP for all apps and can briefly interrupt calls. Existing TCP sessions stay open.

**CHZZK live video** · If a stream works over the web proxy, keep **All apps** connected and select **Open CHZZK via web proxy** on Mac. zRelay opens a temporary Chrome, Edge or Chromium profile. Sign in there if needed. Other apps keep their existing routes.

**Automatic connection on Mac** · To start Connect when you join the phone’s Wi-Fi, disconnect the menu bar app and open [`zRelay.command` from the Mac ZIP](docs/CONNECT.md#mac-wi-fi). Choose **Set up automatically**. Select **Remember this Mac** on the phone and verify both the Mac code and IP before confirming. macOS asks for administrator approval each time.

## Tailscale on Mac

If websites load but Homebrew Tailscale cannot reach its control server, keep **All apps** on and use the paired phone as the Wi-Fi gateway.

1. If already connected, select **Disconnect** in the menu bar. If using terminal Connect, press `q` then Enter. If automatic setup is active, open `zRelay.command` and choose **Disable**.
2. In the **zRelay** menu, select **Tailscale compatibility**, then **Connect**. This makes the tunnel the temporary IPv4 default.
3. Once **Connected · All apps** appears, select **Check Tailscale…**. `SystemDial connected=true` confirms TCP access to the control server. The check leaves your Tailscale account and daemon unchanged.

Check sign-in with `tailscale status` and [test a peer separately](docs/CONNECT.md#ping-and-tailscale).

## Choose what to share

| Mode | Scope |
|---|---|
| [All apps](docs/CONNECT.md#all-apps) | Temporarily routes outbound public IPv4 and IPv6 (`2000::/3`) TCP and UDP ports 1–65535 and ICMP Echo through the phone. Connect sets Cloudflare DNS (`1.1.1.1`, `1.0.0.1`). |
| [Web](docs/PROXY-SETUP.md#use-a-pac-url) · default | HTTPS on port 443. Plain HTTP on port 80 is optional. Use PAC, manual settings or [a separate browser window](docs/CONNECT.md#optional-browser-setup). |
| [Individual ports](docs/CONNECT.md#port-forwarding) | Map a local port to one public TCP or UDP service or request a single phone-side ping. No system routing changes. |

All apps uses a virtual network interface. Applications with their own routes or DNS settings can take a different path. zRelay adds no VPN encryption. Use HTTPS, SSH or other encrypted protocols.

To test public ICMP Echo, run `ping -c 3 1.1.1.1` on Mac or Linux, or `ping -n 3 1.1.1.1` on Windows. The phone must receive an Echo reply. Raw IP and traceroute are unsupported. [How the network path works](docs/HOW-IT-WORKS.md)

[Browser demo](docs/zRelay-demo-en.mp4) · [Browser startup at login](docs/CONNECT.md#start-at-login) · [Terminal controls](docs/CONNECT.md#manual-connection)

Allow or block laptops individually and check traffic by IP. Time and data limits apply to the session. Your phone and Wi-Fi hardware determine how many devices can join. Check your carrier account for billing and sharing allowances.

**To save battery**, close the setup tab after approval and stop sharing on the phone when you finish. For large downloads, [compare relay modes](docs/PERFORMANCE.md#check-your-phone) on your phone. A session data limit keeps forwarding in standard mode.

## Troubleshooting

| Symptom | First check |
|---|---|
| Homebrew reports `No available formula` or suggests `zwallet` | Run `brew update` to refresh the tap, then retry the [installation](docs/CONNECT.md#desktop-apps). |
| Approved, but a site fails | Open the local page. Compare [Requests, TCP and Reply](docs/CONNECT.md#web-traffic) before and after loading the site. |
| Wi-Fi disappears when the phone locks | Check **Settings → Screen lock → Connection history** and [test the local link separately](docs/CONNECT.md#test-with-the-screen-locked). |
| The password changes | Turn off **Use temporary Android hotspot** under **Private Wi-Fi**. |
| Large transfers are slow | Use **Settings → Proxy → Compare on this phone** for a [local test](docs/PERFORMANCE.md#check-your-phone) that uses no mobile data. |

## Development

The Android app uses Java, C and ARM64 assembly. The desktop apps share a Go networking engine. The interfaces use Swift and AppKit on macOS, Go and Win32 on Windows, and C and GTK on Linux. On a [configured Linux host](docs/BUILD.md), run `bash scripts/play-host.sh` to test the relay without signing or installing the app.

[Build the APK](docs/BUILD.md) · [Build an Android App Bundle](docs/PLAY-BUILD.md) · [Benchmarks](docs/PERFORMANCE.md) · [Related projects](docs/ALTERNATIVES.md) · [Report a bug](https://github.com/2lab-ai/zrelay/issues/new)

[Contributing](CONTRIBUTING.md) · [Report a vulnerability](SECURITY.md) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Privacy policy](PRIVACY.md)
