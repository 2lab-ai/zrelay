<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>Use your Android phone’s internet on a laptop or another phone.</strong></p>
<p align="center">
  English · <a href="README.ko.md">한국어</a> &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases/latest">Downloads</a> ·
  <a href="docs/CONNECT.md">Setup</a> · <a href="MANIFESTO.md">Manifesto</a> · <a href="LICENSE">MIT</a>
</p>

Choose the device that needs internet. The sharing phone needs Android 11 or later, mobile data and a plan that allows sharing. No root access or custom certificate is required.

| Device | How to connect |
|---|---|
| [Mac](#get-connected) | Scan the phone’s Wi-Fi QR in the zRelay menu, check the Mac device code and IP on both screens, then approve on the phone. |
| [Windows or Linux](docs/CONNECT.md#manual-pairing) | Pair once with the 12-character phone code. For All apps, match the Connect code and laptop IP, then tap **Allow once** on the phone. |
| [Another phone, no installation](docs/PROXY-SETUP.md#another-phone) | Scan the guest QR to join zRelay Wi-Fi. Set the web proxy for this network on first use. |
| [Laptop browser, no installation](docs/PROXY-SETUP.md#use-a-pac-url) | Use the phone’s proxy configuration URL (PAC) in a browser that supports it. |

## Install

**Phone** · Install `zRelay.apk` from the [latest release](https://github.com/2lab-ai/zrelay/releases/latest). The APK includes all three desktop apps. The Mac menu requires a matching phone app that supports signed Mac approval. Update both devices together, or use the Mac ZIP from the updated phone.

**Laptop with Homebrew** · Install before switching Wi-Fi. The [Homebrew formula](https://github.com/2lab-ai/homebrew-tap/blob/master/Formula/zrelay.rb) downloads the ZIP for your system from GitHub Releases and verifies its SHA-256 checksum. No GitHub sign-in is required.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

Run `zrelay` to reopen the app. The command-line client is `zrelay-connect`. On Windows, run Homebrew in WSL 2 with Windows executable interoperability enabled, or use the Windows ZIP directly.

**Install from ZIP** · If you already have the ZIP from GitHub Releases, skip to step 3. Otherwise [download it from the phone](docs/PROXY-SETUP.md#download-connect-from-the-phone) over local Wi-Fi.

1. For an offline download, [start sharing](#get-connected) on Android. Tap **Show** for the password and join the displayed Wi-Fi in your laptop’s network settings. Enter the full address under **Open on your laptop** in the laptop browser, including `http://` and the port.
2. Match **Laptop IP** on the page with the phone’s request. Tap **Allow web** on the phone and download the ZIP for your OS and CPU.
3. Compare its SHA-256 with **Verify Connect download** on the phone or the matching GitHub release. Extract the entire folder.

| Platform | Open from ZIP | Where to find the app |
|---|---|---|
| macOS 12+ | `zRelay.app` | The [menu bar icons](docs/CONNECT.md#mac-status) show the relay, Internet, local Tailscale and round-trip time. Click them for controls and details. |
| Windows 10 version 2004+ | `zRelay.exe` | Minimize to the notification area. Click the icon to reopen. Keep `wintun.dll` beside the executables. |
| Linux | `zrelay` | Open the GTK 3.24+ window in a desktop session. See [Linux network requirements](docs/CONNECT.md#manual-connection). |

Choose `arm64` for Apple silicon and other ARM64 devices, `amd64` for Intel or AMD x64. The Mac app is ad-hoc signed without Apple notarization. The Windows app has no publisher signature.

## Get connected

For the Mac menu, install the app first. To download it offline, follow steps 1 and 2 and return to [Install from ZIP](#install).

1. On Android, enable mobile data and Wi-Fi and turn off the system hotspot. **All apps** is on after installation or reset. Updates preserve a saved opt-out. Turn it back on for laptop apps if needed. Tap **Start Wi-Fi**, read the notice and grant the requested permissions.
2. If Android opens Wi-Fi settings, disconnect from the current network and leave Wi-Fi on. Return to zRelay to resume setup. Wait for **Private Wi-Fi is ready**.
3. On the phone, tap **Mac · Show Wi-Fi QR**. On the Mac, open `zRelay.app` and choose **Scan Wi-Fi QR code…** in the menu bar. Allow Camera, scan, check the network name and choose **Join**. Allow Location Services so zRelay can verify the Wi-Fi name. No password entry is needed. If already on this Wi-Fi, open the app and skip the scan.
4. Close the QR on the phone. Compare the Mac device code and IP in the Mac menu with the request on the phone. Only if both match, tap **Allow once**. After Connect verifies the signed approval, authorize temporary routes and DNS in the macOS system prompt. Wait for **Connected · All apps**.
5. Open an HTTPS site or use SSH. Keep Connect running. Select **Disconnect** to restore network settings and tap **Stop sharing** on the phone.

**Windows, Linux and terminal users** can [join manually](docs/CONNECT.md#manual-pairing). Stay connected if Wi-Fi reports “No internet.” Restore any proxy settings you changed for zRelay before using All apps. On first pairing, enter the 12-character phone code. For All apps, compare the temporary Connect device code and laptop IP on both screens, then tap **Allow once**. For automatic Mac login, disconnect the menu app and [register your Mac with `zRelay.command`](docs/CONNECT.md#mac-wi-fi).

## Another phone without installing an app

1. On the sharing phone, tap **Start Wi-Fi → Other phone · Wi-Fi QR**. Scan with the other phone’s camera and confirm the connection. No password entry is needed.
2. The QR supplies Wi-Fi credentials only. On first use, save the displayed host and port under **Proxy → Manual** on that Wi-Fi network. You can also [use the PAC URL](docs/PROXY-SETUP.md#another-phone).
3. Open a website. On the sharing phone, match the IP and tap **Allow web**. Reload if needed. Browsers and apps that use the proxy can access HTTP and HTTPS.

## Tailscale on Mac

With **All apps** connected, the menu bar shows the phone’s signed response time. To watch another device instead, select **Choose a Tailscale device…**, pick a name and click **Start ping**. Open **Network details…** to compare the last ten ICMP attempts, the route and the phone’s response time. **Stop peer ping** clears the selection.

Select **Refresh network and ping** to check Google and Cloudflare over HTTPS. **Automatic HTTPS checks** are off at launch. See [what the symbols mean](docs/CONNECT.md#mac-status).

If websites load but Homebrew Tailscale cannot reach its control server, keep **All apps** on and use the paired phone as the Wi-Fi gateway.

1. If already connected, select **Disconnect** in the menu bar. If using terminal Connect, press `q` then Enter. If automatic setup is active, open `zRelay.command` and choose **Disable**.
2. In the **zRelay** menu, select **Tailscale compatibility**, then **Connect**. This makes the tunnel the temporary IPv4 default.
3. Once **Connected · All apps** appears, select **Check Tailscale control path…**. `SystemDial connected=true` confirms TCP access to the control server. The check leaves your Tailscale account and daemon unchanged.

Check sign-in with `tailscale status` and [test a peer separately](docs/CONNECT.md#ping-and-tailscale).

## Choose what to share

| Mode | Scope |
|---|---|
| [All apps](docs/CONNECT.md#all-apps) · default | Temporarily routes outbound public IPv4 and IPv6 (`2000::/3`) TCP and UDP ports 1–65535 and ICMP Echo through the phone. Connect sets Cloudflare DNS (`1.1.1.1`, `1.0.0.1`). |
| [Web](docs/PROXY-SETUP.md#use-a-pac-url) | HTTPS on 443 and HTTP on 80 are enabled on fresh setup. You can disable plain HTTP in Settings. Use PAC, manual settings or [a separate browser window](docs/CONNECT.md#optional-browser-setup). |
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
| Mac cannot find the phone, verify approval or start the tunnel | Check **Show details…** and follow the [Mac connection checks](docs/CONNECT.md#mac-help). A browser download approval alone cannot start the Mac tunnel. |
| Approved, but a site fails | Open the local page. Compare [Requests, TCP and Reply](docs/CONNECT.md#web-traffic) before and after loading the site. |
| Wi-Fi disappears when the phone locks | Check **Settings → Screen lock → Connection history** and [test the local link separately](docs/CONNECT.md#test-with-the-screen-locked). |
| The password changes | Turn off **Use temporary Android hotspot** under **Private Wi-Fi**. |
| Large transfers are slow | Use **Settings → Proxy → Compare on this phone** for a [local test](docs/PERFORMANCE.md#check-your-phone) that uses no mobile data. |

## Development

The Android app uses Java, C and ARM64 assembly. The desktop apps share a Go networking engine. The interfaces use Swift and AppKit on macOS, Go and Win32 on Windows, and C and GTK on Linux. On a [configured Linux host](docs/BUILD.md), run `bash scripts/play-host.sh` to test the relay without signing or installing the app.

[Build the APK](docs/BUILD.md) · [Build an Android App Bundle](docs/PLAY-BUILD.md) · [Benchmarks](docs/PERFORMANCE.md) · [Related projects](docs/ALTERNATIVES.md) · [Report a bug](https://github.com/2lab-ai/zrelay/issues/new)

[Contributing](CONTRIBUTING.md) · [Report a vulnerability](SECURITY.md) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Privacy policy](PRIVACY.md)
