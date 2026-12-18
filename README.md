<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>Use your Android phone’s internet on your laptop.</strong></p>
<p align="center">
  English · <a href="README.ko.md">한국어</a> &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases">Downloads</a> ·
  <a href="docs/CONNECT.md">Setup</a> · <a href="MANIFESTO.md">Manifesto</a> · <a href="LICENSE">MIT</a>
</p>

Your office Wi-Fi drops halfway through a bug report. The screen recording is on your laptop. Only your phone can reach GitHub.

**Leave the file on your laptop.** zRelay creates a private Wi-Fi network and runs a web proxy on your phone. You approve the laptop, then attach the recording in your browser. The HTTPS connection stays encrypted between your browser and GitHub.

![The laptop sends an HTTPS tunnel request over private Wi-Fi. The phone checks approval and opens a connection to the website.](docs/route.svg)

Need Git over SSH or an app that ignores the web proxy? [Full tunnel](docs/CONNECT.md#full-tunnel) can route public TCP, UDP and DNS through the phone. It requires administrator access on the laptop. For web browsing, start below.

## Browse the web

Install [zRelay.apk](https://github.com/2lab-ai/zrelay/releases) on an Android 11+ phone with internet access. **Your laptop can get Connect from the phone while offline.** The default web mode needs no account, administrator access or custom certificate.

1. **Start Wi-Fi.** Turn on Wi-Fi and mobile data, then turn off the system hotspot. For automatic setup, enable **Settings → Automatic setup → Auto proxy discovery** and **Open the setup page**, then save. Tap **Start Wi-Fi**, review the sharing notice and grant Wi-Fi access.
2. **Connect your laptop.** Tap **Show** for the password. Stay connected if the laptop reports “No internet.” Open the full `http://` address shown on the phone, including the port.
3. **Approve the laptop.** Match the laptop IP on both screens and tap **Allow** on the phone. Approve only trusted devices. An IP address can be reassigned.
4. **Choose how to browse.** Use one of the options below, then open a new HTTPS site.

| Method | What to do |
|---|---|
| [zRelay Connect](docs/PROXY-SETUP.md) | On the setup page, check the suggested OS and choose your CPU. Verify and extract the ZIP, run Connect, then enter the phone’s pairing code once. Keep Connect running. |
| [PAC URL](docs/PROXY-SETUP.md#use-a-pac-url) | Save your proxy settings and paste the setup page’s PAC URL into automatic proxy configuration. This works without Connect or discovery. |

Connect finds the paired phone on private Wi-Fi and opens a separate Chrome or Edge window on macOS, Windows and Linux. Linux also supports Chromium. The proxy applies to that window. The Mac’s **Auto proxy discovery** switch alone [may miss the phone](docs/PROXY-SETUP.md#what-the-macs-auto-proxy-discovery-switch-does).

Save your work before you tap **Stop sharing**. The Connect window closes when the session ends. If you used PAC, restore your original settings.

[Watch the Connect demo](https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-en.mp4) · [Start at login](docs/CONNECT.md#start-at-login)

## Full tunnel

On the phone, enable **Settings → Proxy → Full tunnel**, save and restart sharing. This also enables discovery. On the laptop, [verify Connect and check the requirements](docs/CONNECT.md#full-tunnel) before running it with `-full` as administrator. Windows requires a separate Wintun driver library.

Full tunnel lets approved laptops reach public TCP and UDP ports, including SSH on port 22. DNS defaults to `1.1.1.1`. IPv4 ping depends on the phone and destination. The local link uses private Wi-Fi without an extra layer of VPN encryption. Use HTTPS or SSH for sensitive traffic. Press `q` then Enter or Ctrl+C to restore laptop settings.

## What gets shared

- **Web mode.** HTTPS on port 443 is enabled by default. Plain HTTP on port 80 is optional and unencrypted. The web HTTP switch does not restrict TCP port 80 in Full tunnel.
- **Access.** Allow or block laptops individually and see traffic by IP. Set a time or data limit for the whole session. Your phone and Wi-Fi hardware determine how many devices can join.
- **Usage.** The app counts bytes it relays. Check your carrier account for billing and sharing allowances. [How the network path works](docs/HOW-IT-WORKS.md)

## Troubleshooting

| Symptom | First check |
|---|---|
| An app ignores the proxy | Check [Full tunnel requirements](docs/CONNECT.md#full-tunnel). It does not forward incoming ports or connect to private destinations. |
| Approved, but a site fails | Open the local page. Compare [Requests, TCP and Reply](docs/CONNECT.md#web-traffic) before and after loading the site. |
| Wi-Fi disappears when the phone locks | Check **Settings → Screen lock → Connection history** and [test the local link separately](docs/CONNECT.md#test-with-the-screen-locked). |
| The password changes | Turn off **Use temporary Android hotspot** under **Private Wi-Fi**. |
| Large transfers are slow | Use **Settings → Proxy → Compare on this phone** for a [local test](docs/PERFORMANCE.md#check-your-phone) that uses no mobile data. |

## Development

The Android app uses Java, C and ARM64 assembly. The desktop helper uses Go. On a [configured Linux host](docs/BUILD.md), run `bash scripts/play-host.sh` to test the relay without signing or installing the app.

[Build the APK](docs/BUILD.md) · [Build an Android App Bundle](docs/PLAY-BUILD.md) · [Benchmarks](docs/PERFORMANCE.md) · [Related projects](docs/ALTERNATIVES.md) · [Report a bug](https://github.com/2lab-ai/zrelay/issues/new)

[Contributing](CONTRIBUTING.md) · [Report a vulnerability](SECURITY.md) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Privacy policy](PRIVACY.md)
