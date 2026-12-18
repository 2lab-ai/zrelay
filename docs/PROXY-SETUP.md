# Get online from your laptop

[한국어](PROXY-SETUP.ko.md) · [Full tunnel](#full-tunnel) · [Connection checks](CONNECT.md#web-traffic)

**If the laptop has no internet yet, open the address shown on the phone.** The setup page and the bundled Connect download travel over your private Wi-Fi. You can reach them before you set a proxy.

Connect’s default web mode opens a dedicated browser window. For SSH, UDP or other apps, [enable Full tunnel](#full-tunnel) before starting Wi-Fi and use the administrator command below instead of the browser command.

## Download Connect from the phone

1. In zRelay, open **Settings → Automatic setup**. Turn on **Auto proxy discovery** and **Open the setup page**, then tap **Save**. Tap **Start Wi-Fi**. If you changed settings during a session, restart sharing.
2. Join the displayed network on the laptop. Stay connected if it says “No internet.” Enter the full `http://` address shown on the phone, including the port.
3. Match the laptop IP on both screens and tap **Allow** on the phone. The download requires approval. Only approve devices you trust.
4. Under **Download zRelay Connect**, check the suggested operating system and select the processor. A browser on Apple silicon can report Intel. Use **About This Mac** to check.

| Laptop | ZIP to choose | Web mode only |
|---|---|---|
| Mac | `macos-arm64` for Apple silicon, `macos-amd64` for Intel | `./zRelay-Connect` |
| Windows | `windows-amd64` for x64, `windows-arm64` for Arm | `.\zRelay-Connect.exe` in PowerShell |
| Linux | `linux-amd64` for x86_64, `linux-arm64` for aarch64 | `./zRelay-Connect` |

The phone app includes all six ZIPs. It serves the selected file over private Wi-Fi without downloading or running it on Android. If the download is missing or blocked, use [PAC](#use-a-pac-url) or get Connect from [Releases](https://github.com/2lab-ai/zrelay/releases) when online.

**Before opening the ZIP**, [check the ZIP’s SHA-256](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing) using **Verify Connect download** on your phone. Select the exact ZIP filename. You can also use the matching release from a trusted source. Type `shasum -a 256` on Mac, `Get-FileHash -Algorithm SHA256` in PowerShell or `sha256sum` on Linux, followed by the ZIP filename. A checksum from the same local HTTP page can catch corruption but cannot establish who supplied the file. If your system blocks the executable, use PAC and leave security protections on.

## Pair once

Run the command above in a terminal. Enter the phone’s **12-character pairing code** at the prompt. Connect remembers the phone’s public key fingerprint and checks signed replies on your local network. Discovery lets devices on this Wi-Fi request the installation’s public key before approval.

Keep Connect running. Its default mode opens a separate Chrome or Edge window, with Chromium also available on Linux. Use that window for browsing. On each new sharing session, check and approve the laptop IP again. Save your work before disconnecting because the temporary window closes with the session.

In the terminal, press `r` then Enter to reconnect or `q` then Enter to quit. If Connect cannot find the phone, rerun it with `-host` followed by the phone’s displayed private IPv4 address. On Mac and Windows you can also [start Connect at login](CONNECT.md#start-at-login).

## Full tunnel

1. Enable **Settings → Proxy → Full tunnel** on the phone, save and start a new sharing session. Discovery and HTTPS stay on. Join its Wi-Fi. If you need the ZIP, approve the laptop to download it and verify it on the phone first.
2. Quit any other Connect session and record your DNS settings. Follow the [system requirements](CONNECT.md#full-tunnel). From the extracted folder, run `sudo ./zRelay-Connect -full` on Mac or Linux. On Windows, place the matching signed [Wintun](https://www.wintun.net/) DLL beside the executable and run `.\zRelay-Connect.exe -full` in administrator PowerShell. Connect does not request elevated privileges automatically.
3. Read the prompt and type `yes`. Enter the phone’s 12-character pairing code if asked. Check the laptop IP and approve any matching request on the phone. Keep the terminal open. Press `q` then Enter or Ctrl+C to restore routes and DNS. After a forced exit on Mac, restore your previous Wi-Fi DNS settings manually if necessary.

This mode forwards public TCP and UDP traffic, including background apps. DNS defaults to `1.1.1.1`. To change it, append `-dns` and a public IPv4 resolver address. There is no extra VPN encryption on the local Wi-Fi link. Private destinations and inbound port forwarding are unsupported.

## Use a PAC URL

To use a browser that honors the system proxy, copy the full URL ending in `/proxy.pac` from the setup page. This works without Connect and with discovery off. Record your original settings, select one method and restore them when you leave this network.

| System | Where to paste the URL |
|---|---|
| [macOS](https://support.apple.com/guide/mac-help/mchlp25912/mac) | System Settings → Network → Wi-Fi → Details → Proxies → **Automatic proxy configuration** |
| [Windows](https://support.microsoft.com/en-gb/windows/experience/connectivity-networking/use-a-proxy-server-in-windows) | Settings → Network & internet → Proxy → **Use setup script** → Set up |
| [GNOME](https://help.gnome.org/gnome-help/net-proxy.html) | Network → Network proxy → **Automatic** |

Open a new HTTPS site. If it fails to load, check whether **Requests** increases on the setup page. This local page can work even when the browser has no route to the internet.

## What the Mac’s Auto proxy discovery switch does

**Auto proxy discovery** asks the network where to find a proxy script. [WPAD](https://learn.microsoft.com/en-us/windows/win32/winhttp/winhttp-autoproxy-support) commonly uses DHCP or DNS for this step. zRelay leaves Android’s [Wi-Fi Direct](https://developer.android.com/reference/android/net/wifi/p2p/WifiP2pConfig.Builder) DHCP and DNS settings alone. The Mac may never learn the script address from that switch alone.

zRelay serves the same script at `/proxy.pac` and `/wpad.dat` on the displayed proxy port. With discovery enabled, it also tries to serve `/wpad.dat` on the phone’s private Wi-Fi address at port 80. The phone shows whether this port is available. **Connect and the PAC URL both work without port 80.** The phone still checks approval before forwarding web traffic.
