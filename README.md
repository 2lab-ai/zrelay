<p align="center"><img src="docs/icon.svg" width="72" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>Use your Android phone’s internet in a browser on your laptop.</strong></p>
<p align="center">
  English · <a href="README.ko.md">한국어</a> &nbsp; / &nbsp;
  <a href="#download">Download</a> · <a href="docs/CONNECT.md">Setup</a> · <a href="MANIFESTO.md">Manifesto</a> · <a href="docs/BUILD.md">Build</a>
</p>
<p align="center">
  <a href="https://github.com/2lab-ai/zrelay/releases/tag/v0.2.0-preview.10"><img alt="Preview 10" src="docs/preview.svg"></a>
  <a href="LICENSE"><img alt="MIT license" src="docs/mit.svg"></a>
</p>

## GitHub opens on your phone. Your work is on your laptop.

The office internet goes down just as you’re about to attach a screen recording to a GitHub issue. The video is on your Mac. GitHub works on your phone. Your mobile plan says “unlimited,” but its hotspot allowance has run out.

**Keep the file on your Mac.** Join the private Wi-Fi your phone creates. zRelay Connect opens a separate Chrome or Edge window with the phone as its proxy. Approve the laptop on Android and open GitHub in that window. The phone connects to the site and relays your upload. HTTPS stays encrypted from the browser to GitHub.

Your normal hotspot is simpler when you want every app online. Use zRelay for a browser you can connect and disconnect independently, with per-laptop approval and your system proxy left alone. **Your carrier decides how the traffic counts.** A successful upload can’t tell you which allowance was charged.

[How the connection works](docs/HOW-IT-WORKS.md) · [Why device choice matters](MANIFESTO.md) · [Plans and sources](docs/DEVICE-CHOICE.md)

<p align="center"><a href="https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-en.mp4"><img src="docs/setup-en.png" width="100%" alt="Tap Start Wi-Fi on Android, then match the IP in the browser with the request on the phone. Watch the 44-second walkthrough."></a></p>
<p align="center"><a href="https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-en.mp4">Watch the 44-second walkthrough</a> · <a href="docs/zRelay-Manifesto.pdf">Read the manifesto (PDF)</a></p>

## Download

Get the APK and one Connect archive before switching networks. These [preview files](https://github.com/2lab-ai/zrelay/releases/tag/v0.2.0-preview.10) require access to this private repository. No account is needed to run zRelay.

| Device | Download |
|---|---|
| Android 11+ | [zRelay.apk][apk] |
| Mac with Apple silicon | [Connect for macOS · arm64][mac] |
| Mac with Intel | [Connect for macOS · amd64][intel] |
| Windows x64 | [Connect for Windows · amd64][win] |

Install over previews 4–9 to keep your settings. [Migrating from previews 1–3](docs/CONNECT.md#upgrading-a-preview) takes one reinstall. The APK is signed. Desktop builds are unsigned. [Verify your download](docs/BUILD.md#signing).

## Quick start

1. **Start on Android.** Enable Wi-Fi, location and mobile data. Turn off the system hotspot. Tap **Start Wi-Fi** in zRelay and allow precise location on Android 11–12 or Nearby devices on Android 13+.
2. **Connect the laptop.** Tap **Show** for the Wi-Fi password. Join the network on your laptop, even if the laptop says “No internet.” Extract Connect and run the command below from its folder. Enter the phone’s 12-character pairing code once.
3. **Approve the IP.** Match the IP in the window that opens and tap **Allow** on the phone. Open a new tab in that window. Keep Connect running and save your work before disconnecting. The temporary window closes with the session.

| macOS Terminal | Windows PowerShell |
|---|---|
| `./zRelay-Connect` | `.\zRelay-Connect.exe` |

**Next time** your phone reuses its saved Wi-Fi Direct name and password. Type `login on` in the running Connect terminal after pairing. From the [next login](docs/CONNECT.md#start-at-login), Connect opens the window automatically when you rejoin. Approve each laptop again when you start a new sharing session.

<details>
<summary>Android settings for automatic setup and screen lock</summary>

<p align="center"><img src="docs/settings-en.png" width="340" alt="Both automatic setup switches and Keep sharing when locked are on by default."></p>

</details>

## What works

- **Web browsing.** Public HTTP on port 80 and HTTPS via CONNECT on port 443. No root, VPN driver or custom certificate. Other applications keep their normal network settings by default. SSH, UDP, native Git clients and games don’t automatically follow the browser.
- **More than one laptop.** See usage by IP and revoke one laptop while the others keep working. No device quota in the app. Android and Wi-Fi hardware set practical limits. Share the password only with people you trust. IPs can be reassigned.
- **Screen off.** Background sharing is enabled by default and uses extra battery. Set a timer or data budget if you want one. The proxy’s local byte count is independent of the carrier’s meter.

## Large transfers

zRelay can pass bulk data through a kernel pipe after 32 KiB per eligible direction. Check **Kernel relay** under session usage to see how many bytes took this path. **Settings → Proxy → Compare on this phone** runs a [local comparison](docs/PERFORMANCE.md#preview-7) without using mobile data. Turn the switch off and save if the standard path works better. A session data limit always uses the standard path.

## Troubleshooting

| Symptom | Check |
|---|---|
| The Wi-Fi menu says “No internet” | Stay connected and use the Connect window. [Set up PAC or a manual proxy](docs/CONNECT.md#manual-options) if you prefer. |
| The laptop is approved but a site fails | Open the phone’s local setup page. Compare [Requests, TCP and Reply](docs/CONNECT.md#web-traffic) before and after a fresh request. |
| Sharing stops when the phone locks | Open **Settings → Screen lock → Connection history**. [Check the local link and HTTPS separately](docs/CONNECT.md#test-with-the-screen-locked) at the start, at two minutes and at the end. |
| The Wi-Fi password changes | Turn off the temporary Android hotspot option under [Private Wi-Fi](docs/CONNECT.md#saved-wifi). |

## Development

The [Android app](app/src/main/java/ai/twolab/relay) uses Java with a [native relay](app/src/main/cpp) in C and ARM64 assembly. [Connect](desktop) uses the Go standard library. With the [Linux build prerequisites](docs/BUILD.md) installed, run both test and packaging scripts.

```sh
bash scripts/build.sh
bash scripts/desktop.sh
```

If a site’s first IP address stalls, zRelay can try the [other IP family after 225 ms](docs/PERFORMANCE.md#preview-6--2026-12-18). Only the winning connection carries your request.

[Build and test](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml) · [Benchmarks](docs/PERFORMANCE.md) · [Related projects](docs/ALTERNATIVES.md) · [MIT](LICENSE)

[Report a bug](https://github.com/2lab-ai/zrelay/issues/new) with the version, device, OS and first failing step. Omit pairing codes, IPs, passwords and browsing history.

[apk]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay.apk
[mac]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay-Connect-macos-arm64.zip
[intel]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay-Connect-macos-amd64.zip
[win]: https://github.com/2lab-ai/zrelay/releases/download/v0.2.0-preview.10/zRelay-Connect-windows-amd64.zip
