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
| [Mac](#get-connected) | Scan the phone’s code in the zRelay menu, compare the device code and IP on both screens, then allow the Mac on the phone. |
| [Windows or Linux](docs/CONNECT.md#manual-pairing) | Join the Wi-Fi with its password and enter the 12-character phone code once. Compare the device code and IP on both screens, then tap **Allow once** on the phone. |
| [Another phone, no installation](docs/PROXY-SETUP.md#another-phone) | Scan the phone’s code to join its Wi-Fi. Set the web proxy for this network once by hand. |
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

**Install from ZIP** · Get the ZIP from GitHub Releases or [download it from the phone](docs/PROXY-SETUP.md#download-connect-from-the-phone) over its Wi-Fi, without internet. Compare its SHA-256 with **Verify Connect download** on the phone or the matching GitHub release. Extract the entire folder.

| Platform | Open from ZIP | Where to find the app |
|---|---|---|
| macOS 12+ | `zRelay.app` | The [menu bar item](docs/CONNECT.md#mac-status) shows the round-trip time or a mark when something needs attention. Click it for the phone, Internet and Tailscale status and all controls. |
| Windows 10 version 2004+ | `zRelay.exe` | Minimize to the notification area. Click the icon to reopen. Keep `wintun.dll` beside the executables. |
| Linux | `zrelay` | Open the GTK 3.24+ window in a desktop session. See [Linux network requirements](docs/CONNECT.md#manual-connection). |

Choose `arm64` for Apple silicon and other ARM64 devices, `amd64` for Intel or AMD x64. The Mac app is ad-hoc signed without Apple notarization. The Windows app has no publisher signature.

## Get connected

[Install the laptop app](#install) first.

1. On Android, turn on mobile data and turn off the phone’s own hotspot. Tap **Start sharing**. The first time, read the notice, tap **Agree and start** and grant the requested permission.
2. If Android opens its Wi-Fi settings, disconnect from the current network and leave Wi-Fi on. zRelay continues by itself.
3. Tap **Laptop** under **Add a device**. On the Mac, open `zRelay.app`, choose **Scan Wi-Fi QR code…** in the menu bar and hold the phone’s code up to the camera. Check the network name and choose **Join**. Allow Camera and Location Services so zRelay can verify the Wi-Fi name. If the Mac is already on this Wi-Fi, skip the scan.
4. Compare the device code and IP in the Mac menu with the request on the phone. Only if both match, tap **Allow once**. The first time, allow the network helper in the macOS system prompt. Wait for **Connected**.
5. Keep Connect running. When you finish, select **Disconnect** on the laptop and tap **Stop sharing** on the phone.

**A Mac asks for the administrator password only once,** at the first connection. On Windows and Linux, one prompt covers the session. If the connection drops, Connect returns by itself when the phone is back. If you restart sharing on the phone, allow the laptop there again.

**On Windows, Linux and in a terminal**, [join with the password and pair once](docs/CONNECT.md#manual-pairing). Stay connected if Wi-Fi reports “No internet.” Restore any proxy settings you changed for zRelay before using All apps. For automatic Mac login, disconnect the menu app and [register your Mac with `zRelay.command`](docs/CONNECT.md#mac-wi-fi).

**While the phone rests**, its connection can slow down with the screen off. **Keep the screen on, dimmed** [prevents that](docs/CONNECT.md#steady-speed). It uses more battery, and the phone stays unlocked.

## Another phone without installing an app

1. On the sharing phone, tap **Start sharing**, then **Other phone** under **Add a device**. Scan the code with the other phone’s camera and join.
2. The code joins the Wi-Fi only. Set the proxy for this Wi-Fi once by hand. [The sharing phone shows the values and the steps](docs/PROXY-SETUP.md#another-phone).
3. Open a website. On the sharing phone, match the IP and tap **Allow web**. Browsers and apps that use the proxy can access HTTP and HTTPS.

## Tailscale on Mac

With **All apps** connected, the menu bar shows the phone’s signed response time. To watch another device instead, select **Tailscale → Choose device…**, pick a name and click **Start ping**. Open **Network details…** to compare the last ten ICMP attempts, the route and the phone’s response time. **Tailscale → Stop ping** clears the selection.

Select **Refresh network and ping** to test Google and Cloudflare over HTTPS. **Automatic HTTPS checks** are off at launch. See [what the marks mean](docs/CONNECT.md#mac-status).

Homebrew Tailscale needs no extra setting. While connected, zRelay is the temporary IPv4 default route if the paired phone is the Wi-Fi gateway. If another connection such as Ethernet keeps the default, the menu says **Other connection** beside **Tailscale**. zRelay reads Tailscale’s status and never signs in, restarts it or changes its settings.

To test the path to Tailscale’s control server, connect and select **Tailscale → Check control path…**. `SystemDial connected=true` confirms TCP access.

Check sign-in with `tailscale status` and [test a peer separately](docs/CONNECT.md#ping-and-tailscale).

## Choose what to share

| Mode | Scope |
|---|---|
| [All apps](docs/CONNECT.md#all-apps) · default | Temporarily routes outbound public IPv4 and IPv6 (`2000::/3`) TCP and UDP ports 1–65535 and ICMP Echo through the phone. Connect sets Cloudflare DNS (`1.1.1.1`, `1.0.0.1`). |
| [Web](docs/PROXY-SETUP.md#use-a-pac-url) | HTTPS on 443 and HTTP on 80 are enabled on fresh setup. You can turn off plain HTTP under **Settings → Advanced**. Use PAC, manual settings or [a separate browser window](docs/CONNECT.md#optional-browser-setup). |
| [Individual ports](docs/CONNECT.md#port-forwarding) | Map a local port to one public TCP or UDP service or request a single phone-side ping. No system routing changes. |

All apps uses a virtual network interface. Applications with their own routes or DNS settings can take a different path. zRelay adds no VPN encryption. Use HTTPS, SSH or other encrypted protocols.

To test public ICMP Echo, run `ping -c 3 1.1.1.1` on Mac or Linux, or `ping -n 3 1.1.1.1` on Windows. The phone must receive an Echo reply. Raw IP and traceroute are unsupported. [How the network path works](docs/HOW-IT-WORKS.md)

[Browser startup at login](docs/CONNECT.md#start-at-login) · [Terminal controls](docs/CONNECT.md#manual-connection)

Allow or block laptops individually and check traffic by IP. Time and data limits apply to the session. Your phone and Wi-Fi hardware determine how many devices can join. Check your carrier account for billing and sharing allowances.

**To save battery**, close the setup tab after approval and stop sharing on the phone when you finish. For large downloads, [compare transfer modes](docs/PERFORMANCE.md#check-your-phone) on your phone. A session data limit keeps the standard transfer.

## Troubleshooting

| Symptom | First check |
|---|---|
| Homebrew reports `No available formula` or suggests `zwallet` | Run `brew update` to refresh the tap, then retry the [installation](docs/CONNECT.md#desktop-apps). |
| Mac cannot find the phone, verify approval or start the tunnel | Read the reason in the Mac menu and follow the [Mac connection checks](docs/CONNECT.md#mac-help). An **Allow web** for a download does not approve the Mac. |
| Allowed, but a site fails | Open **Connection record** on the local page, which appears after a failure. Compare [Requests, TCP and Reply](docs/CONNECT.md#web-traffic) before and after loading the site. |
| Wi-Fi disappears when the phone locks | Check **Settings → Connection history** and [test the local link separately](docs/CONNECT.md#test-with-the-screen-locked). |
| The password changes | Turn off **Use temporary Android hotspot** under **Settings → Wi-Fi name and password**. |
| Large transfers are slow | Turn on **Settings → Speed and battery → Keep the screen on, dimmed**, then [compare downloads](docs/PERFORMANCE.md#check-your-phone). |

## Development

The Android app uses Java, C and ARM64 assembly. The desktop apps share a Go networking engine. The interfaces use Swift and AppKit on macOS, Go and Win32 on Windows, and C and GTK on Linux. On a [configured Linux host](docs/BUILD.md), run `bash scripts/play-host.sh` to test sharing without signing or installing the app.

[Build the APK](docs/BUILD.md) · [Build an Android App Bundle](docs/PLAY-BUILD.md) · [Benchmarks](docs/PERFORMANCE.md) · [Related projects](docs/ALTERNATIVES.md) · [Report a bug](https://github.com/2lab-ai/zrelay/issues/new)

[Contributing](CONTRIBUTING.md) · [Report a vulnerability](SECURITY.md) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Privacy policy](PRIVACY.md)
