# Connect another phone or set up a laptop offline

[한국어](PROXY-SETUP.ko.md) · [Download Connect](#download-connect-from-the-phone) · [Use a PAC URL](#use-a-pac-url) · [Connection checks](CONNECT.md#web-traffic)

Another phone can join zRelay Wi-Fi with its camera. No app, profile or certificate is required. The QR contains the Wi-Fi password, so show it only to someone you trust.

## Another phone

1. On the sharing phone, tap **Start Wi-Fi → Other phone · Wi-Fi QR**. Keep **All apps** on if you also use Connect.
2. Scan the QR with the other phone and accept the Wi-Fi prompt. Stay on this Wi-Fi if it says “No internet.”
3. The QR sets up Wi-Fi only. On first use, edit this network on the receiving phone. Under **Proxy → Manual**, enter the displayed IP without a URL prefix and the port, then save. On iPhone, open **Settings → Wi-Fi → ⓘ → Configure Proxy → Manual**. If automatic configuration is available, you can paste the PAC URL instead. Keep your previous settings for later.
4. Open a website. On the sharing phone, compare the request with the receiving phone’s Wi-Fi IP. Tap **Allow web** only for a match. Reload if needed. No setup page is required.
5. To confirm the route, temporarily turn off mobile data on the receiving phone and open a new HTTPS site. Check that the reply count increases, then restore mobile data. When finished, block the device or stop sharing. Restore any proxy settings you changed.

The optional local address ending in `/guest` shows the receiving IP and approval status, with buttons to copy the proxy host and PAC URL. It works before approval and does not test an external site on its own. If the request expires, reload this page. If blocked, tap **Unblock** on the sharing phone first and check the new request.

**Allow web** permits public HTTP on port 80 and HTTPS via CONNECT on 443 for apps using the proxy. Both are enabled after fresh setup. Saved choices are retained. Plain HTTP can expose content. Web approval cannot start a Connect tunnel or enable other ports, UDP or ping. If the same network and proxy settings are saved, check that the server and port still match the sharing phone on your next connection.

## Download Connect from the phone

1. On the phone, follow [First connection](CONNECT.md#first-connection). For a dedicated browser only, turn **TCP, UDP and ping** off and enable **Settings → Automatic setup → Auto proxy discovery**. Restart sharing if you change modes.
2. Tap **Show** and join the displayed network on the laptop with the Wi-Fi password. Stay connected if it says “No internet.” Enter the full `http://` address shown on the phone, including the port.
3. Match the laptop IP on both screens and tap **Allow web** on the phone. The download requires approval. Only approve devices you trust.
4. Under **Download zRelay Connect**, check the suggested operating system and select the processor. A browser on Apple silicon can report Intel. Use **About This Mac** to check.

| Laptop | ZIP to choose | Launch from the extracted folder |
|---|---|---|
| Mac | `macos-arm64` for Apple silicon, `macos-amd64` for Intel | `zRelay.app` for the menu bar |
| Windows | `windows-amd64` for x64, `windows-arm64` for Arm | `zRelay.exe` |
| Linux | `linux-amd64` for x86_64, `linux-arm64` for aarch64 | `zrelay` |

The phone app includes all six ZIPs. It serves the selected file over private Wi-Fi without downloading or running it on Android. If the download is missing or blocked, use [PAC](#use-a-pac-url) or get Connect from [Releases](https://github.com/2lab-ai/zrelay/releases) when online.

**Before running Connect**, [check the ZIP’s SHA-256](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing) using **Verify Connect download** on your phone. Select the exact ZIP filename. You can also use the matching release from a trusted source. Type `shasum -a 256` on Mac, `Get-FileHash -Algorithm SHA256` in PowerShell or `sha256sum` on Linux, followed by the ZIP filename. A checksum from the same local HTTP page can catch corruption but cannot establish who supplied the file. If your system blocks the executable, use PAC and leave security protections on.

## Pair once

Restore any PAC or proxy settings you changed for zRelay. Extract the whole ZIP. Run only one copy of Connect.

**Mac menu.** Open `zRelay.app` and [match the Mac device code and IP](CONNECT.md#approve-mac). Tap **Allow once** on the phone. An approved download does not authorize this key. Connect verifies the signed approval before asking for administrator access. The Mac menu needs a matching, updated phone app.

**Windows, Linux and the terminal.** Enter the [12-character phone code](CONNECT.md#manual-pairing) on first pairing. For All apps, compare the temporary Connect device code and laptop Wi-Fi IP on both screens. Tap **Allow once** on the phone. The phone cannot remember this temporary key.

**Mac login.** Choose [**Set up automatically**](CONNECT.md#mac-wi-fi) in `zRelay.command` to register the Mac key. Compare the Mac device code and IP before remembering the Mac. Enter administrator passwords only in system prompts.

- **[All apps](CONNECT.md#all-apps).** Approve administrator access on the laptop. Wait for **All apps connected** and open your usual apps. Connect temporarily sets routes and Cloudflare DNS (`1.1.1.1` and `1.0.0.1`). Windows 10 version 2004 or later needs the included `wintun.dll` next to the executable. Approve UAC. Linux needs IPv6, `pkexec`, `iproute2`, `resolvectl` and the systemd-resolved DNS stub.
- **[Browser only](CONNECT.md#optional-browser-setup).** Use the separate Chrome or Edge window. Linux also supports Chromium. Save work before disconnecting because this window closes with the session. On Mac and Windows you can [open the browser at login](CONNECT.md#start-at-login). The browser login helper cannot start All apps.

Keep Connect running during use. If you restart it while the previous temporary key is still approved on that IP, choose **Block → Unblock** for that IP on the phone and retry. In the terminal, press `r` and Enter to retry or `q` and Enter to quit. If Connect cannot find the phone, add `-host` followed by its private IPv4 address.

## Use a PAC URL

To use a browser that honors the system proxy, copy the full URL ending in `/proxy.pac` from the setup page. This works without Connect and with discovery off. Record your original settings, select one method and restore them when you leave this network.

| System | Where to paste the URL |
|---|---|
| [macOS](https://support.apple.com/guide/mac-help/mchlp25912/mac) | System Settings → Network → Wi-Fi → Details → Proxies → **Automatic proxy configuration** |
| [Windows](https://support.microsoft.com/en-gb/windows/experience/connectivity-networking/use-a-proxy-server-in-windows) | Settings → Network & internet → Proxy → **Use setup script** → Set up |
| [GNOME](https://help.gnome.org/gnome-help/net-proxy.html) | Network → Network proxy → **Automatic** |

Open a new HTTPS site. If it fails to load, check whether **Requests** increases on the setup page. This local page can work even when the browser has no route to the internet.

## What the Mac’s Auto proxy discovery switch does

**For the macOS authorization prompt when you join Wi-Fi, use [Connect’s automatic setup](CONNECT.md#mac-wi-fi).** The Mac’s **Auto proxy discovery** switch only looks for a proxy script. It cannot start All apps, route ping or connect Tailscale. [WPAD](https://learn.microsoft.com/en-us/windows/win32/winhttp/winhttp-autoproxy-support) commonly uses DHCP or DNS for this step. zRelay leaves Android’s [Wi-Fi Direct](https://developer.android.com/reference/android/net/wifi/p2p/WifiP2pConfig.Builder) DHCP and DNS settings alone. The Mac may never learn the script address from that switch alone.

zRelay serves the same script at `/proxy.pac` and `/wpad.dat` on the displayed proxy port. With discovery enabled, it also tries to serve `/wpad.dat` on the phone’s private Wi-Fi address at port 80. The phone shows whether this port is available. **Connect and the PAC URL both work without port 80.** The phone still checks approval before forwarding web traffic.
