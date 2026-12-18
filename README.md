<p align="center"><img src="docs/icon.svg" width="68" alt=""></p>
<h1 align="center">zRelay</h1>
<p align="center"><strong>Use your Android phone’s internet from a laptop browser.</strong></p>
<p align="center">
  English · <a href="README.ko.md">한국어</a> &nbsp; / &nbsp;
  <a href="https://github.com/2lab-ai/zrelay/releases">Downloads</a> ·
  <a href="docs/CONNECT.md">Setup</a> · <a href="MANIFESTO.md">Manifesto</a> · <a href="LICENSE">MIT</a>
</p>

Your office Wi-Fi drops halfway through a bug report. The screen recording is on your laptop. Only your phone can reach GitHub.

**Leave the file on your laptop.** zRelay creates a private Wi-Fi network and runs a web proxy on your phone. You approve the laptop, then attach the recording in your browser. The HTTPS connection stays encrypted between your browser and GitHub.

![The laptop sends an HTTPS tunnel request over private Wi-Fi. The phone checks approval and opens a connection to the website.](docs/route.svg)

## Get connected

Download `zRelay.apk` from [Releases](https://github.com/2lab-ai/zrelay/releases) before switching networks. You need an Android 11+ phone with internet access and a browser that supports a web proxy. No account, root access or custom certificate is required.

1. **Start sharing.** Turn on Wi-Fi and mobile data, then turn off the system hotspot. In zRelay, tap **Start Wi-Fi**, review the sharing notice and grant the requested Wi-Fi access.
2. **Join from your laptop.** Tap **Show** for the password. Stay on this network if the laptop reports “No internet.” Open the full `http://` address shown on your phone.
3. **Approve the laptop.** Match the laptop IP on both screens and tap **Allow** on the phone. Only approve devices you trust. An IP address can be reassigned.
4. **Configure the browser.** Save your proxy settings. Paste the setup page’s PAC URL into automatic proxy configuration, or enter the phone IP and port as the HTTPS proxy. Open a new HTTPS page to check the connection.

When you finish, tap **Stop sharing** and restore your proxy settings.

### Prefer a separate browser window?

[zRelay Connect](docs/CONNECT.md#optional-browser-setup) opens Chrome or Edge with the proxy set for that window. Download the helper for your Mac or Windows laptop, enable **Settings → Automatic setup → Set up the laptop proxy** before sharing, then run Connect. Enter the pairing code on first use. Save your work before disconnecting because the window closes with the session.

[Watch the Connect demo](https://github.com/2lab-ai/zrelay/raw/refs/heads/main/docs/zRelay-demo-en.mp4) · [Start at login](docs/CONNECT.md#start-at-login)

## What gets shared

- **Web traffic.** HTTPS on port 443 is enabled by default. Plain HTTP on port 80 is optional and unencrypted. Apps that ignore proxy settings, UDP and games may stay offline.
- **Access.** Allow or block laptops individually and see traffic by IP. Set a time or data limit for the whole session. Your phone and Wi-Fi hardware determine how many devices can join.
- **Usage.** The app counts bytes it relays. Check your carrier account for billing and sharing allowances. [How the network path works](docs/HOW-IT-WORKS.md)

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
