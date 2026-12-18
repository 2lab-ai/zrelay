# Get online from your laptop

[한국어](PROXY-SETUP.ko.md) · [Connection checks](CONNECT.md#web-traffic)

**If the laptop has no internet yet, open the address shown on the phone.** The setup page and the bundled Connect download travel over your private Wi-Fi. You can reach them before you set a proxy.

## Download Connect from the phone

1. On the phone, turn on **All apps** and tap **Start Wi-Fi**. For a dedicated browser only, leave **TCP, UDP and ping** off and turn on **Settings → Automatic setup → Auto proxy discovery** instead. Restart sharing if you change modes.
2. Join the displayed network on the laptop. Stay connected if it says “No internet.” Enter the full `http://` address shown on the phone, including the port.
3. Match the laptop IP on both screens and tap **Allow** on the phone. The download requires approval. Only approve devices you trust.
4. Under **Download zRelay Connect**, check the suggested operating system and select the processor. A browser on Apple silicon can report Intel. Use **About This Mac** to check.

| Laptop | ZIP to choose | Launch from the extracted folder |
|---|---|---|
| Mac | `macos-arm64` for Apple silicon, `macos-amd64` for Intel | Open `zRelay.command` to choose automatic or one-time setup |
| Windows | `windows-amd64` for x64, `windows-arm64` for Arm | `.\zRelay-Connect.exe` in PowerShell |
| Linux | `linux-amd64` for x86_64, `linux-arm64` for aarch64 | `./zRelay-Connect` |

The phone app includes all six ZIPs. It serves the selected file over private Wi-Fi without downloading or running it on Android. If the download is missing or blocked, use [PAC](#use-a-pac-url) or get Connect from [Releases](https://github.com/2lab-ai/zrelay/releases) when online.

**Before running Connect**, [check the ZIP’s SHA-256](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing) using **Verify Connect download** on your phone. Select the exact ZIP filename. You can also use the matching release from a trusted source. Type `shasum -a 256` on Mac, `Get-FileHash -Algorithm SHA256` in PowerShell or `sha256sum` on Linux, followed by the ZIP filename. A checksum from the same local HTTP page can catch corruption but cannot establish who supplied the file. If your system blocks the executable, use PAC and leave security protections on.

## Pair once

Restore any PAC or proxy settings you changed for zRelay.

**For automatic All apps on Mac**, extract the verified ZIP to a permanent local folder such as `~/Applications`. If you enabled browser startup at login, save your work and run `./zRelay-Connect -autostart disable` in the Connect folder first. Open `zRelay.command` and choose **Set up automatically**. [Pair the phone and register this Mac](CONNECT.md#mac-wi-fi) using the two separate codes. For each connection, use Touch ID if offered or your administrator password in the macOS system prompt. Never type the password into a web page.

**For a manual connection**, choose **Just once** on Mac or run the executable without flags. Enter the phone’s **12-character pairing code** at the prompt. Connect remembers the public key fingerprint and verifies the phone’s signed mode selection. With discovery enabled, devices on this Wi-Fi can request the installation’s public key before approval.

- **[All apps](CONNECT.md#all-apps).** Approve administrator access each time. Wait for **All apps connected** and open your usual apps. Connect temporarily sets routes and Cloudflare DNS (`1.1.1.1` and `1.0.0.1`). Windows 10 version 2004 or later needs the included `wintun.dll` next to the executable. Approve UAC. Linux needs IPv6, `pkexec`, `iproute2`, `resolvectl` and the systemd-resolved DNS stub.
- **[Browser only](CONNECT.md#optional-browser-setup).** Use the separate Chrome or Edge window. Linux also supports Chromium. Save work before disconnecting because this window closes with the session. On Mac and Windows you can [open the browser at login](CONNECT.md#start-at-login). The browser login helper cannot start All apps.

For manual connections, keep Connect running. In each new sharing session, check and approve the laptop IP again. Press `r` then Enter to retry or `q` then Enter to quit and let Connect clean up. If Connect cannot find the phone, run the executable with `-host` followed by the displayed private IPv4 address.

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
