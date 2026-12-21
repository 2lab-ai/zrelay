# Connect another phone or set up a laptop offline

[한국어](PROXY-SETUP.ko.md) · [Download Connect](#download-connect-from-the-phone) · [Use a PAC URL](#use-a-pac-url) · [Connection checks](CONNECT.md#web-traffic)

A second phone needs no app. Use Android’s hotspot for internet across apps, or configure a web proxy on zRelay’s private Wi-Fi. On a laptop, the local setup page and Connect download work before you configure a proxy or have internet access.

## Another phone

### Internet across apps with Android’s hotspot

1. On the sharing phone, turn on mobile data. Tap **Stop sharing** if zRelay is running. Select **Other phone · Android Wi-Fi hotspot → Open settings**. If needed, search Android Settings for “hotspot.”
2. Turn on a password-protected Wi-Fi hotspot. Join from the other phone using Android’s own hotspot QR or password. Anyone with the password can join without zRelay approval.
3. To check the connection, temporarily turn off mobile data on the other phone and open a new site. Restore mobile data afterwards. When finished, turn off the hotspot in Android Settings.

Android controls this traffic. zRelay cannot meter, limit, block or stop it. Carrier charges and tethering limits may apply. **Use temporary Android hotspot** in zRelay creates a local-only network and cannot provide this system hotspot.

### Web only on zRelay’s private Wi-Fi

1. To restrict access to web traffic, turn off **Settings → Proxy → TCP, UDP and ping** on the sharing phone. Leave HTTPS on, save and [start private Wi-Fi](CONNECT.md#first-connection). If sharing is already running, restart it. With TCP, UDP and ping enabled, approval permits all public TCP and UDP ports and ping.
2. Tap **Show Wi-Fi QR** and scroll to **Another phone · Web only**. Scan with the other phone’s camera and join. Keep the QR private because it includes the password. If scanning fails, use the Wi-Fi name and **Show** on the main screen. Stay connected despite “No internet.”
3. On the other phone, open the full local `http://` address, including the port. Close the QR dialog on the sharing phone. Compare the IP on the page with the request and tap **Allow** only for a match.
4. On the other phone, edit this Wi-Fi network and note the original proxy setting. Choose **Proxy → Manual**. Enter **Proxy host** as the phone’s IP alone, without `http://` or a path. Enter **Port** separately and save. Reopen **Show Wi-Fi QR** to find both values.
5. Open a new HTTPS site in a browser that uses this proxy. The local page alone does not test internet access. Apps that ignore proxy settings cannot use this path. Restore the previous proxy setting when finished, then block the device or stop sharing.

If the request expires, reload the local page. If blocked, tap **Unblock** on the sharing phone first. Recheck the new IP request. If the page opens but websites fail, [check the traffic counters](CONNECT.md#web-traffic).

## Download Connect from the phone

1. On the phone, follow [First connection](CONNECT.md#first-connection). For a dedicated browser only, turn **TCP, UDP and ping** off and enable **Settings → Automatic setup → Auto proxy discovery**. Restart sharing if you change modes.
2. Tap **Show** and join the displayed network on the laptop with the Wi-Fi password. Stay connected if it says “No internet.” Enter the full `http://` address shown on the phone, including the port.
3. Match the laptop IP on both screens and tap **Allow** on the phone. The download requires approval. Only approve devices you trust.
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

**Windows, Linux and the terminal.** Enter the [12-character manual code](CONNECT.md#manual-pairing) on first pairing. On Mac, `zRelay.command` offers **Just once** or [**Set up automatically**](CONNECT.md#mac-wi-fi). Both use the manual code on first pairing. For login startup, keep the verified folder in `~/Applications` and disable browser startup first. Compare the Mac code and IP before remembering it on the phone. Enter administrator passwords only in system prompts.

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
