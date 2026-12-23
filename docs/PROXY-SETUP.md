# Connect another phone or set up a laptop offline

[한국어](PROXY-SETUP.ko.md) · [Download Connect](#download-connect-from-the-phone) · [Use a PAC URL](#use-a-pac-url) · [Connection checks](CONNECT.md#web-traffic)

Another phone uses the web through zRelay without an app, profile or certificate. The code on the sharing phone holds the Wi-Fi password, so show it only to someone you trust.

## Another phone

1. On the sharing phone, tap **Start sharing**, then **Other phone** under **Add a device**.
2. Scan the code with the other phone’s camera and join the Wi-Fi. Stay connected if it says “No internet.”
3. Set the proxy once by hand. The code joins the Wi-Fi only and cannot do this. In the Wi-Fi settings of the other phone, open this network, set the proxy to manual and enter the two values from the sharing phone. **Copy the values on that phone** shows a second code for a page with copy buttons. Where the settings offer automatic configuration, one address (PAC) from **Wi-Fi password and addresses** replaces both values.
4. Open a website on the other phone. On the sharing phone, tap **Allow web** only if the IP matches the other phone’s Wi-Fi IP. If the site shows an error, open it again.
5. When you finish, stop sharing or block the device, and set the proxy back to **None**. The Wi-Fi keeps the proxy values. Next time, check that they still match the sharing phone.

To confirm the route, turn off mobile data on the other phone for a moment, open a new HTTPS site and check that the page says **Web connected**.

The page of the second code ends in `/guest`. It names the next step for that phone and works before approval. If the request expired, tap **Ask again**. If the phone is blocked, tap it on the sharing phone, choose **Unblock** and allow the new request.

**Allow web** permits public HTTP on port 80 and HTTPS via CONNECT on 443 for apps using the proxy. Both are on after fresh setup, and saved choices are kept. Plain HTTP can expose content. This approval cannot start a Connect tunnel or enable other ports, UDP or ping.

## Download Connect from the phone

1. On the phone, [start sharing](CONNECT.md#first-connection) and tap **Laptop → Get zRelay for the laptop**. The screen shows the Wi-Fi password and the address for the laptop.
2. Join that Wi-Fi on the laptop. Stay connected if it says “No internet.” Enter the full address under **Open on your laptop** in the browser, including `http://` and the port.
3. Match the IP on both screens and tap **Allow web** on the phone. The download needs this approval. Only approve devices you trust.
4. Tap the download button for your system. If the processor differs, choose the ZIP under **Other ways to connect**. A Mac names its processor under **About This Mac**.

| Laptop | ZIP to choose | Launch from the extracted folder |
|---|---|---|
| Mac | `macos-arm64` for Apple silicon, `macos-amd64` for Intel | `zRelay.app` for the menu bar |
| Windows | `windows-amd64` for x64, `windows-arm64` for Arm | `zRelay.exe` |
| Linux | `linux-amd64` for x86_64, `linux-arm64` for aarch64 | `zrelay` |

The phone holds all six ZIPs, so the laptop needs no internet. If the download is missing or blocked, use [PAC](#use-a-pac-url) or get Connect from [Releases](https://github.com/2lab-ai/zrelay/releases) when online.

**Before running Connect**, [check the ZIP’s SHA-256](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing) using **Verify Connect download** on your phone. Select the exact ZIP filename. You can also use the matching release from a trusted source. Type `shasum -a 256` on Mac, `Get-FileHash -Algorithm SHA256` in PowerShell or `sha256sum` on Linux, followed by the ZIP filename. A checksum from the same local HTTP page can catch corruption but cannot establish who supplied the file. If your system blocks the executable, use PAC and leave security protections on.

## Pair once

Restore any PAC or proxy settings you changed for zRelay. Extract the whole ZIP and run only one copy of Connect. The **Allow web** for the download does not approve Connect.

- **Mac menu.** Open `zRelay.app` and [approve the Mac](CONNECT.md#approve-mac).
- **Windows, Linux and the terminal.** Enter the [12-character phone code](CONNECT.md#manual-pairing) the first time. The [requirements](CONNECT.md#manual-connection) name what each system needs.
- **Mac login.** Choose [**Set up automatically**](CONNECT.md#mac-wi-fi) in `zRelay.command` to register the Mac.
- **[Browser only](CONNECT.md#optional-browser-setup).** Connect opens a separate Chrome or Edge window, or Chromium on Linux. The window closes with the session, so save work first. On Mac and Windows you can [open it at login](CONNECT.md#start-at-login).

Keep Connect running during use. After one administrator prompt, All apps reconnects by itself until you disconnect. In the terminal, press `r` and Enter to try at once or `q` and Enter to quit. If Connect cannot find the phone, add `-host` followed by its private IPv4 address.

## Use a PAC URL

To use a browser that honors the system proxy, copy the full URL ending in `/proxy.pac` from the setup page. If the page offers the app first, the URL is under **Other ways to connect**. This works without Connect and with discovery off. Record your original settings, select one method and restore them when you leave this network.

| System | Where to paste the URL |
|---|---|
| [macOS](https://support.apple.com/guide/mac-help/mchlp25912/mac) | System Settings → Network → Wi-Fi → Details → Proxies → **Automatic proxy configuration** |
| [Windows](https://support.microsoft.com/en-gb/windows/experience/connectivity-networking/use-a-proxy-server-in-windows) | Settings → Network & internet → Proxy → **Use setup script** → Set up |
| [GNOME](https://help.gnome.org/gnome-help/net-proxy.html) | Network → Network proxy → **Automatic** |

Open a new HTTPS site. If it fails to load, look at the setup page. While it still asks for the proxy, no request has reached the phone. **Connection record** appears after a failure and counts the requests. This local page can work even when the browser has no route to the internet.

## What the Mac’s Auto proxy discovery switch does

**For the macOS authorization prompt when you join Wi-Fi, use [Connect’s automatic setup](CONNECT.md#mac-wi-fi).** The Mac’s **Auto proxy discovery** switch only looks for a proxy script. It cannot start All apps, route ping or connect Tailscale. [WPAD](https://learn.microsoft.com/en-us/windows/win32/winhttp/winhttp-autoproxy-support) commonly uses DHCP or DNS for this step. zRelay leaves Android’s [Wi-Fi Direct](https://developer.android.com/reference/android/net/wifi/p2p/WifiP2pConfig.Builder) DHCP and DNS settings alone. The Mac may never learn the script address from that switch alone.

zRelay serves the same script at `/proxy.pac` and `/wpad.dat` on the displayed proxy port. With discovery enabled, it also tries to serve `/wpad.dat` on the phone’s private Wi-Fi address at port 80. The info symbol beside **Settings → Advanced → Auto proxy discovery** on the phone says whether this port is available. **Connect and the PAC URL both work without port 80.** The phone still checks approval before forwarding web traffic.
