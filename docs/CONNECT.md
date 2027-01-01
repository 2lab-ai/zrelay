# Connect a laptop to zRelay

[한국어 안내](#한국어) · [First connection](#first-connection) · [Mac approval](#approve-mac) · [Mac troubleshooting](#mac-help) · [Mac menu bar](#mac-status) · [All apps](#all-apps) · [Automatic setup on Mac](#mac-wi-fi) · [Ping and Tailscale](#ping-and-tailscale) · [Optional browser setup](#optional-browser-setup) · [Browser startup at login](#start-at-login) · [Screen lock test](#test-with-the-screen-locked)

Start sharing on the phone, join its Wi-Fi on the laptop and allow the laptop on the phone. A Mac joins by scanning a QR code. Windows, Linux and the terminal pair once with the phone code. For [another phone without an app](PROXY-SETUP.md#another-phone), use the **Other phone** code.

## First connection

1. Use a phone with Android 11 or later. Turn on mobile data, turn off the phone’s own hotspot and tap **Start sharing**.
2. The first time, read the notice and tap **Agree and start**. Then allow what Android asks for. That is Nearby devices on Android 13 and later. On Android 11 and 12, it is precise location with Location turned on.
3. If Android opens its Wi-Fi settings, tap the connected network, then **Disconnect**. Leave Wi-Fi on. zRelay continues by itself.
4. When the screen says **Sharing**, tap **Laptop** under **Add a device**. Then follow the steps for the [Mac menu](#approve-mac) or for [Windows, Linux and the terminal](#manual-pairing).

Stay on this Wi-Fi if the laptop says “No internet.” Restore any proxy or PAC settings you changed for zRelay before you use All apps. If the laptop has no app yet, [download it from the phone](PROXY-SETUP.md#download-connect-from-the-phone).

**All apps on laptops** under **Settings → Who may connect** is on from the start, and an update keeps your choice. For web only, see [browser setup](#optional-browser-setup) or [PAC](#web-proxy).

<a id="approve-mac"></a>

### Approve a Mac from the menu bar

The menu needs **All apps on laptops** and matching zRelay apps on both devices. Update both if prompted.

1. Open `zRelay.app`. It looks for the phone by itself. If it is disconnected, select **Connect**. If the Mac is already on the phone’s Wi-Fi, go to step 3.
2. In the Mac menu, choose **Scan Wi-Fi QR code…** and hold the phone’s code up to the camera. Check the Wi-Fi name and click **Join**. The Mac can leave its current network. Allow Camera and Location Services when prompted. zRelay uses the location permission to check the Wi-Fi name (SSID) and requests no coordinates. The code holds the Wi-Fi password, so show it only to a device you trust.
3. The phone shows **A Mac asks to connect**. Compare the device code and the IP with the Mac menu. Tap **Allow once** only if both match. If either differs, tap **Block**. An **Allow web** from a download does not connect the menu.
4. The first time, macOS asks for an administrator password to install the [network helper](#mac-helper). Enter it only in the macOS prompt. Connect opens it after it has verified the phone’s signed approval for this Mac key, IP and session. Later connections do not ask. Wait for **Connected**.
5. When you finish, select **Disconnect** on the Mac and tap **Stop sharing** on the phone. For later sessions, [remember the Mac](#mac-wi-fi) only if you trust it.

**Optional phone check.** On the phone, tap **Laptop → Show six-digit code** and keep it open. On the Mac, choose **Use six-digit code…**, enter the digits and click **Confirm**. The code changes every 30 seconds. The phone accepts the current and the previous code once, for up to 3 minutes while the code is on the screen. After 5 requests in a minute, wait a minute. This only checks the phone. You still approve the Mac on the phone.

<a id="mac-help"></a>

### If the Mac cannot connect

The Mac menu says what is wrong and what helps. Fix the cause, then choose **Retry**. If disconnected, select **Connect**.

| What you see | What to check |
|---|---|
| No camera or scan permission | In System Settings → Privacy & Security, allow Camera, and allow zRelay under Location Services for the Wi-Fi name. Without scanning, join in macOS Wi-Fi settings with the name and password from **Laptop → Windows, Linux or no camera** on the phone. |
| QR mismatch or changed phone identity | Stop and check the sharing phone. Scan its current code again. Approve a replacement phone only after verifying the new request on both screens. |
| Phone not found | Check that the Mac joined the phone’s Wi-Fi and has an IPv4 address. Allow Local Network access if prompted. Restart sharing with **All apps on laptops** on if discovery failed. |
| Update requested or approval could not be verified | Update the phone app to match the Mac. Check that the phone is the Wi-Fi gateway and that the device code and the IP match. A saved phone or a six-digit code alone cannot start a tunnel. |
| Blocked or approval timed out | Approval waits up to 2 minutes. If you blocked the Mac, tap it on the phone and choose **Unblock** first. Retry on the Mac, then compare the new request. |
| No administrator prompt or connection lost | Check sharing and the data limit on the phone. After a canceled prompt, retry and allow the network helper. If macOS asks for the password at every connection, allow zRelay in the background under System Settings → General → Login Items. If Wi-Fi dropped, rejoin it and check for a new request. Run only one copy of Connect. |

<a id="manual-pairing"></a>

### Windows, Linux and terminal pairing

1. On the phone, tap **Laptop → Windows, Linux or no camera**. Join that Wi-Fi on the laptop. The eye symbol shows the password.
2. Choose **Connect** in the [desktop app](#desktop-apps) or run [terminal Connect](#manual-connection). The first time, enter the 12-character **Phone code** from the same screen. It identifies the phone. The six-digit code is for the Mac menu only.
3. For All apps, compare the device code and the IP on both screens. Tap **Allow once** only if both match, then allow the administrator prompt on the laptop.

**One administrator prompt covers the session.** A Mac asks only the first time and keeps a [network helper](#mac-helper). If the connection drops, Connect returns by itself when the same phone answers, without another prompt, until you choose **Disconnect** or quit. If the phone started a new sharing session, allow the laptop there again. A new prompt opens only after you pair another phone, or when you retry after a refused prompt or a problem on the laptop.

Connect creates a new key each time it starts, so the phone cannot remember it. If an earlier approval remains on that IP, choose **Block → Unblock** for the laptop on the phone and retry. [Mac automatic setup](#mac-wi-fi) uses a separate Mac key.

## Desktop apps

Extract the entire ZIP. Run one copy of Connect at a time. Quit a terminal session with `q` and Enter or disable Mac automatic setup before connecting in the app.

| Platform | Open | Controls |
|---|---|---|
| macOS 12+ | `zRelay.app` | Use [Mac menu approval](#approve-mac). Homebrew Tailscale needs no extra setting. |
| Windows | `zRelay.exe` | Select **Connect**. See [Windows app](#windows-app). Keep the Wintun DLL in the same folder. |
| Linux | `zrelay` | Use a graphical session with GTK 3.24+ and choose **Connect** in the [Linux window](#linux-window). Keep the helper, desktop file and icon together. |

Run these Homebrew commands before switching Wi-Fi. Homebrew downloads the ZIP for your system from GitHub Releases and verifies its SHA-256 checksum. No GitHub sign-in is required. On Windows, run the commands in WSL 2 with Windows executable interoperability enabled or download the Windows ZIP directly.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

If Homebrew reports `No available formula` or suggests `zwallet`, run `brew update` and retry the install. If the error persists, check the registered tap with `brew tap-info 2lab-ai/tap`.

<a id="windows-app"></a>

### Windows app

The window shows the state and what you can do. While connected, it also shows the path from the laptop over the phone to the Internet and, with All apps, the phone’s response time. The line to the Internet is solid while open connections carry data. The app does not contact a test site.

Tap **Allow once** on the phone, then allow `zRelay-Connect` in the Windows prompt. The permission also covers reconnecting to this phone until you choose **Disconnect** or quit. If the prompt does not appear, look for a flashing shield on the taskbar.

**A lost connection comes back by itself,** without another prompt. The window says **Reconnecting**, with the reason below the laptop or the phone. If it takes longer, **Retry** shortens the wait. If the phone started a new sharing session, approve this laptop there again. Windows asks again only after you pair another phone, or when you choose **Retry** after a refused prompt or a problem on this laptop.

Closing or minimizing the window keeps the connection. The icon in the notification area shows the state. Click it to open the window, or right-click it to connect, disconnect or quit. **Quit zRelay** ends the connection and restores the network settings. Signing out and shutting down do the same. If you cancel them, choose **Connect** again.

| Window | What to do |
|---|---|
| **Allow on your phone** | Tap **Allow once** only if the device code and the IP match on both screens. |
| **Phone not found** | Turn on sharing and join the phone’s Wi-Fi on the laptop. If you changed phones, choose **Pair another phone**. |
| **Reconnecting** or **Connecting** | Nothing at first. If it lasts, check that the phone is near and still sharing. |
| **Network routes not set** or **DNS not set** | Stay on the phone’s Wi-Fi. Check the message below the title, then choose **Retry**. If a VPN controls the route, disconnect it only if allowed. |
| **Network adapter did not start** | Keep all files of the ZIP in one folder and turn off other VPNs. |
| **Phone data limit reached** or **Phone cannot allow laptops now** | Raise the data limit, or start sharing again with **All apps** on. The laptop notices the change by itself. |
| **Approval not confirmed** | An earlier approval can remain on this IP. Choose **Block → Unblock** for this laptop on the phone and allow the new request. |
| **Blocked on the phone** | Tap **Unblock** for this laptop in zRelay on the phone, then **Retry**. |
| **Windows permission needed** or **Laptop setup did not finish** | Choose **Retry** and allow `zRelay-Connect` when Windows asks. |
| **Network settings not confirmed** | Choose **Retry**. While zRelay is still checking, the button is **Quit zRelay**, and the check goes on without the window. If the laptop is offline without zRelay, restart Windows. |

**Windows route codes** · If the problem repeats, share the bracketed code only. In `[R05 IF23]`, R05 means that another VPN carries the traffic of this laptop. IF23 means its interface 23. To identify it, run `Get-NetAdapter -IncludeHidden -InterfaceIndex 23` in PowerShell with the number shown. An E number is the Windows error. A temporary adapter may already have closed.

| Code | What zRelay was checking |
|---|---|
| R01–R02 | The Wi-Fi link and the route to the phone |
| R03–R04 | The Wintun adapter and the Windows routing table |
| R05–R06 | A VPN that carries the traffic, with a default route or a split one |
| R07 | Existing DNS on the temporary adapter |
| R08–R09 | IPv4 or IPv6 availability |
| R10–R11 | IPv4 or IPv6 interface settings, including MTU |
| R12–R13 | The temporary IPv4 or IPv6 address |
| R14–R15 | Adding IPv4 or IPv6 routes |
| R16 | Whether both DNS servers use the tunnel |
| R17 | The adapter stopped while connected. zRelay connects again by itself |

Hyper-V switches and virtual adapters that do not carry the traffic can stay on. If IPv6 is off on the laptop, zRelay carries IPv4 only. If only the IPv6 default route belongs to another virtual adapter, IPv6 keeps using that adapter and does not go through the phone.

For web access while you check, quit zRelay and use the [PAC address](PROXY-SETUP.md#use-a-pac-url). Restore the original proxy settings before reconnecting all apps.

The CLI is available as `zrelay-connect`. The Mac Wi-Fi setup scripts are in the ZIP.

<a id="linux-window"></a>

### Linux window

The window shows the state and, if you have something to do, one sentence about it. While All apps is connected it also shows the phone’s response time and the path from the laptop to the phone and the Internet. An orange or red symbol marks the place that slows or stops the connection. The Internet symbol is gray while no open connection carries data. The app does not contact a test site. If the setup of the laptop fails, **Details** shows what it needs.

Stay on the phone’s Wi-Fi, even if the laptop reports no Internet.

Tap **Allow once** on the phone. When the window says **Allow zRelay-Connect**, enter the administrator password in the system window. The permission lasts until you choose **Disconnect** or close the window, and also covers reconnecting to this phone. If no password window appears, look behind other windows.

**A lost connection comes back by itself,** without another password. The window says **Reconnecting** and marks the place with the reason if it is known. If it takes longer, **Retry** shortens the wait. If the phone started a new sharing session, allow this laptop there again. Linux asks for the password again only after you pair another phone, or when you choose **Retry** after a refused password or a problem on this laptop.

**Closing the window ends the connection.** It stays open until your network settings are restored. To keep the connection, leave the window open.

| Window | What to do |
|---|---|
| **Allow on your phone** | Tap **Allow once** only if the device code and the IP match on both screens. |
| **Phone not found** | Turn on sharing and join the phone’s Wi-Fi on the laptop. If you changed phones, choose **Pair another phone**. |
| **Slow** | In zRelay on the phone, turn on **Keep the screen on, dimmed**, or move closer. |
| **Reconnecting** | Nothing at first. If it lasts, check that the phone is near and still sharing. |
| **Network routes not set** | Turn off other VPNs. The laptop keeps trying. **Retry** shortens the wait. |
| **DNS not set** | Turn on systemd-resolved with its local DNS stub and turn off other VPNs. The laptop keeps trying. |
| **Network adapter did not start** | Quit other VPNs and other copies of zRelay. Check that `/dev/net/tun` exists. |
| **Phone data limit reached** or **Phone cannot allow laptops now** | Raise the data limit, or start sharing again with **All apps** on. The laptop notices the change by itself. |
| **Approval not confirmed** | An earlier approval can remain on this IP. Choose **Block → Unblock** for this laptop on the phone and allow the new request. |
| **Blocked on the phone** | Tap **Unblock** for this laptop in zRelay on the phone, then **Retry**. |
| **Administrator password needed** or **Laptop setup did not finish** | Choose **Retry** and enter the administrator password. If it fails again, check the [requirements](#manual-connection). |
| **Network settings not confirmed** | Choose **Retry**. While zRelay is still checking, the button is **Quit zRelay**, and the check goes on without the window. If the laptop is offline without zRelay, restart it. |

<a id="mac-status"></a>

## Mac menu bar

The menu bar item shows the zRelay symbol and the round-trip time in milliseconds. If something needs attention, a short mark replaces the number. Click the item for the full status. VoiceOver reads the state, every hop and its latest result.

| Next to the symbol | What it means |
|---|---|
| Number | The latest round trip to your phone, or to the Tailscale device you selected. One second or more is shown in `s`. |
| `>3 s` | The current ping has been waiting for over three seconds. |
| × | The latest check of the phone or the selected device got no reply. |
| – | No recent result. |
| Triangle and phone | The phone has missed two checks in a row. zRelay keeps trying. |
| Triangle and globe | The Internet does not reply or needs sign-in. |
| Triangle and dot grid | Tailscale is offline or the selected device stopped replying. |
| Triangle | The connection stopped. Open the menu for the reason. |
| Key | Approve this Mac on the phone. |
| Three dots | zRelay is looking for the phone or connecting. |
| Circular arrows | zRelay is reconnecting or checking the connection by itself. |

A dimmed symbol without a mark means that zRelay is not connected.

**Read the menu.** The top line says whether the connection works, with one sentence if you have something to do. The largest number is the current round trip, next to the recent replies. Below it are **Phone**, **Internet** and **Tailscale**, in the order that traffic takes. Green works, orange needs attention and red does not reply. Gray is not checked.

**If the link drops,** zRelay reconnects by itself as soon as the phone is back. The same phone needs no click until you choose **Disconnect** or quit. If the phone started a new sharing session, approve this Mac there again. zRelay stops and shows the reason if the phone declines this Mac or you cancel the macOS prompt.

**Retry.** While the tunnel is up, **Retry** builds it again. It moves to the top of the menu if the phone, the Internet, Tailscale or the selected device does not reply or is slow.

<a id="mac-helper"></a>

**The network helper** sets routes and DNS while zRelay is connected. The first connection installs it with your administrator password. After that, connecting, restarting the Mac and updating the app need no password. macOS asks again only if a release has to replace the helper itself. If the phone’s identity changes, zRelay asks whether to replace the saved phone, without a password. Deleting the app keeps the helper. To remove it, disconnect and run this command first. The next connection installs it again.

```sh
sudo zrelay-connect --network-remove
```

Without Homebrew, use `/Applications/zRelay.app/Contents/Resources/zRelay-Connect` in place of `zrelay-connect`, or the path where you keep the app.

**Check a device.** With Homebrew Tailscale running, choose **Tailscale → Choose device…**, select a name or enter its IPv4 address in `100.64.0.0/10`, then click **Start ping**. The app checks ICMP about every 5 seconds, waiting for the previous check to finish. A separate probe after a reply reports a direct path or **DERP** with a relay region when available. The path can change between probes. A peer reply alone cannot confirm Internet access or which connection carried it. **Tailscale → Stop ping** and **Quit zRelay** clear the selection and history. Disconnecting zRelay alone leaves the checks running.

**Check Internet access.** Choose **Refresh network and ping** while connected, or **Refresh** in the details window. zRelay contacts Google and Cloudflare with HTTPS HEAD requests. **Automatic HTTPS checks** are off at launch. Enable them to repeat the requests every 30 seconds. The Internet turns green when both sites return HTTP 204. One success is shown as **Partly working**. A redirect may indicate sign-in. These checks may use mobile data. [Privacy policy](../PRIVACY.md)

**Open Network details…** for the last ten attempts and their average, interfaces, routing, TCP and UDP connections, rates, traffic totals and both HTTPS results. The average covers replies only. A timeout is a cross and an attempt without a result is a dot. Point at the chart for the time of each attempt. Results disappear when they get old: phone 9 seconds, Tailscale 25, selected device 35, Internet 45. Opening `zRelay.app` again from Finder or Spotlight also opens this window.

**Compare the hops.** If the phone replies quickly but the Internet is slow, the mobile network is the slow part: pause large uploads, or move the phone to where its signal is better. If only the selected device is slow, check its path and compare another device. If both slow down, check the local Wi-Fi and compare phone response times with the screen on and locked.

**Tailscale** uses the phone while zRelay holds the temporary IPv4 default route. zRelay requests that route for every connection and reads Tailscale’s status without changing it. If another connection such as Ethernet keeps the default, the menu says **Other connection** beside **Tailscale**. **Tailscale → Check control path…** appears while the route is active.

**On a Mac with a camera housing,** macOS can run out of room for the item. If macOS reports the item hidden, zRelay drops the number and keeps the symbol. If the symbol is hidden too, a small capsule appears directly below the housing. Turn it off with **Show below the camera if hidden**. If you see neither, open `zRelay.app` again for the details window. Its **Menu** button has every control.

## All apps

Restore any proxy or PAC settings you changed for zRelay. This mode needs no proxy. If it is off, turn on **All apps on laptops** under **Settings → Who may connect** and tap **Save**. Stop sharing and start again. The switch turns on **Auto proxy discovery** and **TCP, UDP and ping** together. With the switch off, laptops get the web only. The sharing notice returns when the scope changes.

<a id="mac-wi-fi"></a>

### Automatic setup on Mac

**For login startup**, disconnect the menu bar app and get the Mac ZIP from the phone’s local setup page. Connect connects when you join the paired phone’s Wi-Fi. This works independently of captive portal detection and the Mac’s Auto proxy discovery switch.

1. **Keep Connect in place.** Join the phone’s private Wi-Fi and extract the verified Mac ZIP to a permanent local folder such as `~/Applications`. Keep the files together. If you enabled [browser startup at login](#start-at-login), save your work and run `./zRelay-Connect -autostart disable` in the Connect folder first.
2. **Pair the phone.** Open `zRelay.command` and choose **Set up automatically**. The first time, enter the 12-character **Phone code**. The phone shows it under **Laptop → Windows, Linux or no camera**.
3. **Register the Mac.** When the phone shows **A Mac asks to connect**, compare the IP and the device code (for example, `AAAA-BBBB-CCCC`) on the two screens. Only if both match, check **Remember this Mac** and tap **Remember and allow**. **Allow once** grants access for the current session only.
4. **Authorize the connection.** The first time, approve the macOS system prompt with an administrator password. It installs the [network helper](#mac-helper). Enter that password only in the system prompt. Connect never receives or stores it.

**Next time**, start sharing with **All apps on laptops** on and join the Wi-Fi from the Mac. For automatic Wi-Fi joining, use [saved Wi-Fi](#saved-wifi) and enable Auto-Join on the Mac. A per-user LaunchAgent starts watching at setup and at Mac login. Connect checks the paired phone’s signature and the phone verifies the registered Mac’s signature before granting its IP access. If the approval expires while no data moves, allow the Mac again for that session.

**To retry or stop**, reopen `zRelay.command` and choose **Reconnect**, **Disable** or **Cancel**. Disabling automatic setup on the Mac leaves the phone’s registration intact. On the phone, **Settings → Remembered Macs → Forget** removes it and ends the current connection. **Block** on a remembered Mac does the same.

**If Internet does not start after approval**, check that **All apps on laptops** is on. Browser-only sharing cannot route arbitrary Mac apps. If nothing happens, check the Mac’s Wi-Fi and its registration on the phone. Check Local Network access and Login Items in System Settings. Save your work and try **Reconnect**. The Mac download lacks Apple notarization. If macOS blocks it, keep security protections on and use [PAC for web access](#web-proxy).

### Manual connection

If automatic setup is active on the Mac, reopen `zRelay.command` and choose **Disable** first.

| Laptop | How to start after extracting the ZIP | Requirements |
|---|---|---|
| macOS | Choose **Just once** in `zRelay.command` or run `./zRelay-Connect` | Approve the system prompt |
| Windows | Run `.\zRelay-Connect.exe` in PowerShell | Windows 10 version 2004 or later. Keep the bundled Wintun files together and approve UAC. |
| Linux | Run `./zRelay-Connect` | Enable IPv6. Have `pkexec`, `iproute2`, `resolvectl` and the local systemd-resolved DNS stub available. |

1. Start Connect as shown above. The first time, enter the [12-character phone code](#manual-pairing). Connect verifies the phone’s signed replies.
2. Compare the device code and the IP with the request on the phone, then tap **Allow once**. Allow administrator access on the laptop. This lasts until you quit, and on a Mac it is needed only once. Wait for **All apps connected** and leave Connect running.
3. If the connection drops, Connect prints the reason once and returns by itself. If the laptop is the cause, check the requirements and other VPN routes. Connect keeps trying. Press `r` and Enter to try at once, or when Connect waits for it.
4. Press `q` and Enter to exit. Wait for Connect to remove its temporary routes and DNS settings, then tap **Stop sharing**. To cut off one laptop, tap it on the phone and choose **Block**.

### Ping and Tailscale

Use these checks after either automatic or manual setup. To isolate the phone’s connection, disconnect other internet links on the laptop and check its traffic counters on the phone.

1. Run `curl -I https://example.org` to check DNS and HTTPS. Use `curl.exe` in Windows PowerShell. Run `ping 1.1.1.1` to test public ICMP Echo. Some networks block Echo.
2. For Tailscale, leave the exit node off to avoid competing default routes. Connect All apps first, then start Tailscale. With the Tailscale CLI, find an online device in `tailscale status`. Replace `PEER` below with its Tailscale IP.
3. Run `tailscale ping --until-direct=false --c=3 PEER` to check for a direct or relayed path. Try `tailscale ping --tsmp --c=2 PEER` to test WireGuard, then `ping PEER` to check OS-level Echo. The peer’s firewall or tailnet policy can block the last test. [Tailscale diagnostics](https://tailscale.com/docs/reference/troubleshooting/network-configuration/tcp-connection-two-devices)

**Mac with Homebrew Tailscale.** If web requests work but Tailscale cannot reach the control server, quit manual Connect with `q` and Enter. Keep **All apps on laptops** on. In the extracted folder, open `zRelay-Tailscale.command` or run `./zRelay-Connect -mac-primary` and approve the temporary IPv4 default. This option requires the paired phone to be the current Wi-Fi gateway. It keeps the local phone route on Wi-Fi and releases its temporary gateway when Connect stops. It does not reconnect by itself. After an interruption, press `r` and Enter. It does not sign in, restart Tailscale or switch accounts. Run `Check.command` while connected. `SystemDial connected=true` confirms a TCP connection to the control server. Login and peer connectivity are separate checks. If Tailscale needs login, inspect `tailscale switch --list` before starting a new login. To return to standard All apps, quit and start Connect without this option.

A successful peer ping alone does not identify the upstream network. On macOS the Tailscale app may [bind traffic to a specific interface](https://github.com/tailscale/tailscale/issues/21198). Tailscale over zRelay on a physical Mac is unverified.

### Traffic scope

Connect uses a virtual interface (TUN) for public outbound IPv4 and IPv6 (`2000::/3`) TCP and UDP ports 1–65535, including 80 and 443, and ICMP Echo. It configures Cloudflare DNS (`1.1.1.1` and `1.0.0.1`). Apps with their own DNS settings and more specific routes can take a different path. This mode adds no VPN encryption. Use encrypted applications.

When both sides support it, **All apps** can reuse one phone UDP socket for traffic from the same laptop source port and IP family to multiple public destinations. The phone accepts replies only from the addresses and ports contacted. Other connections can use separate sockets. A carrier may rewrite the public port or block UDP, so a direct Tailscale path is never guaranteed.

The laptop’s ping payload stays local. Connect returns a reply only after the phone receives a matching Echo response. Raw IP forwarding, traceroute and inbound port opening are unsupported. [How it works](HOW-IT-WORKS.md#all-apps)

## Web proxy

Record the original proxy settings. Copy the URL ending in `/proxy.pac` from the setup page and paste it into the field below. You can also enter the phone’s IP and port by hand for HTTP and HTTPS. Use one method at a time. Match the laptop IP on the phone and tap **Allow web**.

| System | Where to paste the PAC URL |
|---|---|
| macOS | System Settings → Network → Wi-Fi → Details → Proxies → Automatic proxy configuration |
| Windows | Settings → Network & internet → Proxy → Use setup script |
| Linux (GNOME) | Network → Network proxy → Automatic |

Open a fresh HTTPS site to check the connection. On fresh setup, the web proxy forwards HTTPS on port 443 and HTTP on port 80. Saved choices are retained. Plain HTTP can expose request and response contents. To share HTTPS only, turn off **HTTP · 80** under **Settings → Advanced**, save and restart sharing. The local setup page still works. Web-only approval never grants other ports, UDP or ping.

**When you finish**, tap **Stop sharing** on the phone and restore the laptop’s original proxy settings. To disconnect one laptop, tap it on the phone and choose **Block**. An IP can be reassigned, so block unused addresses.

## Port forwarding

1. Under **Settings → Advanced**, turn off **Auto proxy discovery** and turn on **TCP, UDP and ping**. Save and restart sharing. Join the private Wi-Fi and open the address under **Open on your laptop**.
2. Before downloading, match the pending laptop IP on the phone and choose **Manual laptop access… → Allow all ports**. This authorizes all public TCP and UDP ports and ping for that IP. If you already tapped **Allow web**, block and unblock the laptop, then answer its new request. Download and verify the ZIP if needed. These commands skip pairing.
3. Replace `192.168.49.1:8787` with the displayed address and port. Stop each command with **Ctrl+C** before switching networks. Run one command per terminal. Replace `ssh.example.org` with your own server. On Windows, use `.\zRelay-Connect.exe` for the executable.

```sh
./zRelay-Connect -relay 192.168.49.1:8787 -tcp 2222=ssh.example.org:22
./zRelay-Connect -relay 192.168.49.1:8787 -udp 1053=1.1.1.1:53
./zRelay-Connect -relay 192.168.49.1:8787 -ping 1.1.1.1
```

From another terminal, try `ssh -p 2222 user@127.0.0.1` or `dig @127.0.0.1 -p 1053 example.org`. You can also use an HTTP CONNECT client directly for TCP. Use encrypted applications because these commands do not add encryption. Any local process can use the forwarded port.

The ping command runs once. It measures ICMPv4 or ICMPv6 Echo between the phone and the first eligible address, excluding laptop Wi-Fi and DNS. This does not change the system routing table or the laptop’s normal ping command. Android or a network may block Echo. HTTP 403 indicates a setting, approval or quota issue, 502 indicates an unavailable destination or socket, and 504 means no matching reply within two seconds. A timeout alone cannot establish that the server is down.

Each forwarding command maps one IPv4 loopback port to one public destination. For an IPv6 destination use brackets, e.g. `1053=[2606:4700:4700::1111]:53`. UDP uses one local TCP tunnel per sender with a 90-second idle timeout, up to 64 senders. Each payload can be 0–65,507 bytes. Full queues drop packets. Loss on the Wi-Fi link can delay later packets. For applications without a configurable local destination, use [All apps](#all-apps).

## Optional browser setup

**zRelay Connect** sets the proxy in a temporary Chrome or Edge window on macOS, Windows and Linux. Linux also supports Chromium. It leaves system proxy settings alone. If you used PAC or manual setup, restore your original settings first.

1. **Share the web only.** Turn off **All apps on laptops** under **Settings → Who may connect**. Under **Advanced**, keep **Auto proxy discovery** and **Open the setup page** on. Save and restart sharing if it is already running. With discovery on, devices on this Wi-Fi can request the installation’s public key before approval.
2. **Get Connect.** [Download it from the phone](PROXY-SETUP.md#download-connect-from-the-phone) and verify the ZIP. The local download is not encrypted.
3. **Run Connect.** Extract the ZIP to a permanent folder, open a terminal there and run the command below. Desktop builds lack Apple notarization and a Windows publisher signature. If blocked, leave security protections on and use PAC.
4. **Pair in the terminal.** Enter the phone’s 12-character code on first pairing. Connect verifies the phone’s signed replies. If prompted, match the laptop IP and tap **Allow web**. Keep using the terminal for this separate browser.

| macOS or Linux terminal | Windows PowerShell |
|---|---|
| `./zRelay-Connect` | `.\zRelay-Connect.exe` |

**If the setup page stays closed**, check both switches under **Advanced** and restart sharing after changing them. In Connect, press `r` then Enter to retry. If the window is open, type the phone’s address there. On Linux, check that Chrome, Chromium or Edge is available under `/usr/bin`.

**The Mac’s Auto proxy discovery switch** searches for a configuration file through the network. zRelay serves `/wpad.dat` on local port 80 when available, but leaves network discovery settings unchanged. If the Mac cannot find it, [paste the PAC URL](PROXY-SETUP.md#use-a-pac-url) or use Connect. Both work without port 80.

## Start at login

**The commands below start a dedicated browser on macOS and Windows.** For All apps, disable browser startup and use [automatic setup on Mac](#mac-wi-fi) or a manual connection.

To start the browser at login, pair the phone, then type **`login on`** and press Enter **inside the running Connect terminal**. Use `login status` to check or `login off` to remove startup. These commands keep your current session open. They work in manual browser mode only.

At your next computer login, Connect waits for the paired phone’s Wi-Fi and opens the dedicated browser automatically. Keep the executable in place. Enable auto-join in laptop Wi-Fi settings if desired. You still approve each new sharing session on the phone.

If Connect starts at login, open another terminal in its folder. Append `-lang ko` to the enable command for Korean.

| Action | macOS Terminal | Windows PowerShell |
|---|---|---|
| Start at next login | `./zRelay-Connect -autostart enable` | `.\zRelay-Connect.exe -autostart enable` |
| Check status | `./zRelay-Connect -autostart status` | `.\zRelay-Connect.exe -autostart status` |
| Reopen the window on discovery | `./zRelay-Connect -autostart reconnect` | `.\zRelay-Connect.exe -autostart reconnect` |
| Stop for this login | `./zRelay-Connect -autostart stop` | `.\zRelay-Connect.exe -autostart stop` |
| Stop and remove startup | `./zRelay-Connect -autostart disable` | `.\zRelay-Connect.exe -autostart disable` |

**Save your work first.** Stopping, reconnecting or disabling the running login helper closes its temporary window. Stop it before launching a manual copy or using `-system`, `-restore` or `-forget`. Startup uses a per-user LaunchAgent on macOS and a Startup shortcut on Windows. It leaves system proxy settings alone.

<a id="saved-wifi"></a>

## Saved Wi-Fi

Under **Settings → Wi-Fi name and password**, leave **Use temporary Android hotspot** off to keep the same name and password. The phone encrypts the saved password. Leave the field empty to keep it. To change it, choose **New password → Save**. Every device then needs the new password.

A custom name takes 1–32 printable ASCII characters and a password takes 8–63. If the name lacks `DIRECT-` followed by two letters or digits, zRelay adds `DIRECT-zR-` and may shorten it to 32 characters. Use the displayed name.

If the private Wi-Fi does not open, turn on the temporary hotspot and restart sharing. Android then picks a new name and password each time. Turning it off brings your saved network back.

<a id="steady-speed"></a>

## Steady speed while the phone rests

The connection can slow down when the phone’s screen is off. **Keep the screen on, dimmed** prevents that. It is off from the start. Turn it on under **Settings → Speed and battery**. It applies at once and ends with sharing.

After 20 seconds without a touch the screen turns almost black but stays awake. Tap to return. The phone stays unlocked during that time and uses more battery than with the screen off.

## Screen lock and recovery

Android can hide the Wi-Fi Direct group while the phone is locked. zRelay keeps sharing as long as the same interface, address and listener are active. While it checks, current transfers go on and new requests wait. A confirmed change of network stops sharing.

If Android closes the private Wi-Fi, zRelay can open the **saved Wi-Fi** again with the same name and password. This needs **Keep sharing when locked**, unchanged settings, Wi-Fi on, no data limit and no stop timer. zRelay tries three times, after 1, 3 and 8 seconds, and three times again after a minute of stable sharing. If Android ends the app, the same applies until the phone restarts. After a recovery, allow each device again. A remembered Mac can ask by itself. Downloads may need a restart. **Stop sharing** cancels the recovery.

**Settings → Connection history** keeps the last ten events on this phone with the screen and power state. Copy or clear them there. No passwords, Wi-Fi names, laptop addresses or browsing history are recorded. A power setting by itself cannot establish the cause. [Android Low Power Standby](https://developer.android.com/reference/android/os/PowerManager#isLowPowerStandbyEnabled()) can restrict the network of a running foreground service.

- **Settings → Speed and battery → Keep sharing when locked** is on from the start and uses extra battery. It works best with **Exempt from battery saving**, which is next to it. zRelay asks for that when sharing starts, and the home screen says so if it is off. Android may still limit background activity.
- Android clears the exemption when an app is uninstalled. **Settings → Connection history** has an entry each time it changes while you share. A Galaxy phone does not list an exempt app under **Never sleeping apps**, because its battery use is already **Unrestricted**. Nothing has to be added there.
- Closing the app from Recents keeps sharing active. **Stop sharing** in the app or notification ends the session.
- Under **Settings → Who may connect**, leave **End an approval after** empty to keep approvals for the session. Block unused addresses because IPs can be reassigned. **Stop sharing after** and **Data limit** are under **Settings → Limits** and work separately. The data limit counts uploads and downloads of all devices. Your carrier’s figures may differ.
- **Settings → Advanced → Connections at once** sets the limit shared by all devices, 32,768 unless you lower it. Your phone may support fewer. If the limit is reached, leave Connect running. It keeps room for DNS and new connections, so retry only the request that timed out. [Capacity and its limits](PERFORMANCE.md#capacity-and-memory)
- In browser mode, Connect waits up to 90 seconds after the last verified reply of the phone. With `-system` it waits about 12 seconds. Losing the adapter or address can end the session sooner.

**Save before disconnecting.** Press `q` then Enter to quit a manual session. In browser mode, exiting or disconnecting closes the dedicated window and removes its temporary profile.

## Web traffic

**Allowed** means the phone granted access. To see whether data moves, open a fresh HTTPS site in the browser that uses the proxy. Then open **Connection record** on the phone: tap the device first. The laptop page shows the same record after a failure. Opening example.com makes an external request and may use mobile data.

- **Requests** stays flat for a cached page or a reused tunnel. Try a new site. In browser mode, use the dedicated window. For All apps, check that Connect is still running.
- For **DNS** and **Address**, check the phone’s active network, including a VPN on the phone.
- For **TCP fail**, try the same site in the phone’s browser.
- **Reply** also counts a connection that returned only a TLS message. Check the page itself.

Counters include other apps and tabs on that IP and omit destination names. Blocking the device or stopping sharing clears them. Allowed laptops can read `/diagnostics` at the local setup address. Reading it does not renew an approval.

## Test with the screen locked

Pair once, join the phone’s Wi-Fi and keep **Auto proxy discovery** on. Run **one** command in a second terminal in the Connect folder. The test leaves your browser and proxy settings alone. For internet checks, enable HTTPS and approve the laptop before locking the phone. **Mobile data charges may apply.**

| Test | macOS or Linux | Windows PowerShell |
|---|---|---|
| Local link only | `./zRelay-Connect -check 2m` | `.\zRelay-Connect.exe -check 2m` |
| Local link and web | `./zRelay-Connect -check 30m -check-web https://example.com/` | `.\zRelay-Connect.exe -check 30m -check-web https://example.com/` |
| One speed sample | `./zRelay-Connect -check 2m -check-url https://example.com/file.bin` | `.\zRelay-Connect.exe -check 2m -check-url https://example.com/file.bin` |

- **Local link.** Lock the phone when prompted. Every three seconds Connect checks signed UDP and HTTP replies for the requested duration (`5s`–`60m`). A local success alone says nothing about the internet.
- **Web.** With `-check 30m`, Connect sends a fresh HTTPS HEAD request through the proxy at **0, 2 and 30 minutes**. Use the first result as a baseline. Lock the phone and compare later results. At two minutes or less it checks only the start and end. Each check requires the same verified phone, session and link. The last can take 15 extra seconds. No page body is requested.
- **Results.** A skipped sample means the local verification failed. `CONNECT 403` calls for checking approval, HTTPS and quota. For `CONNECT 502`, see [Web traffic](#web-traffic). After `CONNECT 200`, check TLS and the site’s HTTP code. Even `HTTP 405` shows the server responded, though it may reject HEAD. These samples cannot establish uninterrupted connectivity.
- **Speed.** Replace the file example with a real public HTTPS file. Lock the phone **before** running the command. It downloads once, up to 8 MiB of content plus overhead. Use either `-check-url` or `-check-web`. Both require a public HTTPS URL without credentials, port, query or fragment and do not follow redirects.

## Manual options

- The phone app follows the language of the phone. Change it under **Settings → Language**. In a laptop terminal, add `-lang ko` for Korean.
- If discovery fails, pass `-host` followed by the phone’s displayed private IPv4 address. Connect still checks the signature.
- `-system` asks before changing the macOS Wi-Fi proxy or Windows user proxy. Conflicting settings prevent activation. After a crash, exit other copies, run `-restore` and check the settings.
- For [PAC or manual setup](#first-connection), use the phone’s displayed address. Restore the laptop’s original proxy settings when you finish.

## 한국어

[첫 연결](#첫-연결) · [Mac 승인](#approve-mac-ko) · [Mac 연결 문제](#mac-help-ko) · [Mac 메뉴 막대](#mac-status-ko) · [모든 앱](#모든-앱) · [Mac 자동 설정](#mac-wi-fi-ko) · [ping과 Tailscale](#ping과-tailscale) · [전용 브라우저 자동 설정](#전용-브라우저-자동-설정) · [로그인 시 브라우저 자동 실행](#로그인할-때-자동-실행하기) · [화면 잠금 진단](#화면-잠금-진단)

휴대폰에서 공유를 시작하고, 노트북을 그 Wi-Fi에 연결한 다음, 휴대폰에서 노트북을 승인하세요. Mac은 QR 코드를 스캔해 연결합니다. Windows·Linux와 터미널은 처음 한 번 휴대폰 코드로 등록합니다. [앱 없이 다른 휴대폰](PROXY-SETUP.ko.md#another-phone-ko)에서 웹을 쓰려면 **다른 휴대폰** 코드를 쓰세요.

### 첫 연결

1. Android 11 이상 휴대폰에서 모바일 데이터를 켜고 기본 핫스팟을 끈 뒤 **공유 시작**을 누르세요. 앱은 휴대폰의 언어를 따릅니다. 영어로 나오면 **Settings → Language → 한국어 → Save**를 선택하세요.
2. 처음에는 안내를 읽고 **동의하고 시작**을 누르세요. 이어서 Android가 묻는 권한을 허용하세요. Android 13 이상은 주변 기기 권한, Android 11·12는 정확한 위치 권한입니다. Android 11·12에서는 위치도 켜야 합니다.
3. Android Wi-Fi 설정이 열리면 연결된 네트워크를 누르고 **연결 해제**를 누르세요. Wi-Fi는 켜 두세요. zRelay가 이어서 시작합니다.
4. 화면에 **공유 중**이 뜨면 **기기 추가**에서 **노트북**을 누르세요. 그다음 [Mac 메뉴](#approve-mac-ko)나 [Windows·Linux와 터미널](#manual-pairing-ko)의 순서를 따르세요.

노트북에 ‘인터넷 없음’이 떠도 Wi-Fi 연결을 유지하세요. 모든 앱을 쓰기 전에 zRelay용으로 바꾼 프록시나 PAC 설정을 원래대로 돌리세요. 노트북에 앱이 없으면 [휴대폰에서 받으세요](PROXY-SETUP.ko.md#휴대폰에서-connect-받기).

**설정 → 연결할 수 있는 기기 → 노트북의 모든 앱**은 처음부터 켜져 있고, 업데이트해도 선택한 값이 유지됩니다. 웹만 쓰려면 [전용 브라우저](#전용-브라우저-자동-설정)나 [PAC](#웹-프록시)를 보세요.

<a id="approve-mac-ko"></a>

#### Mac 메뉴 막대에서 연결하고 휴대폰에서 승인하기

Mac 메뉴로 연결하려면 **노트북의 모든 앱**이 켜져 있고 두 기기의 zRelay 버전이 맞아야 합니다. 업데이트 안내가 뜨면 함께 업데이트하세요.

1. Mac에서 `zRelay.app`을 열면 휴대폰을 찾기 시작합니다. 연결이 끊긴 상태라면 **연결**을 누르세요. 이미 전용 Wi-Fi에 연결했다면 3단계로 가세요.
2. Mac 메뉴에서 **Wi-Fi QR 코드 스캔…**을 누르고 휴대폰의 코드를 카메라에 비추세요. Wi-Fi 이름을 확인하고 **연결**을 누르면 현재 네트워크가 바뀔 수 있습니다. 카메라와 위치 서비스 요청을 허용하세요. zRelay는 위치 권한으로 Wi-Fi 이름(SSID)만 확인하며 좌표를 요청하지 않습니다. 코드에 Wi-Fi 암호가 들어 있으니 믿는 기기에만 보여 주세요.
3. 휴대폰에 **Mac이 연결을 요청해요**가 뜨면 기기 코드와 IP를 Mac 메뉴의 값과 대조하세요. 둘 다 같을 때만 **한 번 승인**을 누르고, 하나라도 다르면 **차단**을 누르세요. 파일을 받을 때 누른 **웹 승인**으로는 Mac 메뉴가 연결되지 않습니다.
4. 처음 연결할 때 macOS가 [네트워크 도우미](#mac-helper-ko)를 설치하려고 관리자 암호를 묻습니다. 암호는 macOS 권한 창에만 입력하세요. Connect는 이 Mac의 키와 IP, 현재 공유에 대한 휴대폰의 승인 서명을 확인한 뒤에 권한 창을 엽니다. 다음 연결부터는 묻지 않습니다. **연결됨**이 뜨면 끝입니다.
5. 마칠 때는 Mac에서 **연결 해제**, 휴대폰에서 **공유 종료**를 누르세요. 믿는 Mac이라면 [다음 공유에도 기억](#mac-wi-fi-ko)하도록 설정할 수 있습니다.

**휴대폰을 한 번 더 확인하려면** 휴대폰에서 **노트북 → 6자리 코드 보기**를 누르고 창을 열어 두세요. Mac에서 **6자리 코드로 확인…**을 누르고 숫자를 입력한 뒤 **확인**을 누르세요. 코드는 30초마다 바뀝니다. 창이 열린 동안 최대 3분간 현재 코드와 바로 전 코드를 한 번만 쓸 수 있습니다. 1분에 5번까지 요청할 수 있고, 한도에 걸리면 1분 뒤에 다시 하세요. 이 코드는 휴대폰만 확인합니다. Mac 승인은 휴대폰에서 따로 해야 합니다.

<a id="mac-help-ko"></a>

#### Mac 연결 문제 해결

Mac 메뉴에 무엇이 잘못됐는지와 해결 방법이 나옵니다. 원인을 고친 뒤 **다시 시도**를 누르세요. 연결이 끊긴 상태라면 **연결**을 누르세요.

| 증상 | 확인할 내용 |
|---|---|
| 카메라를 사용할 수 없거나 스캔 권한이 없음 | 시스템 설정 → 개인정보 보호 및 보안에서 카메라를 허용하고, Wi-Fi 이름을 확인할 수 있도록 위치 서비스에서 zRelay를 허용하세요. 스캔 없이 연결하려면 휴대폰의 **노트북 → Windows, Linux 또는 카메라 없음**에 있는 이름과 암호로 macOS Wi-Fi 설정에서 연결하세요. |
| QR이 일치하지 않거나 휴대폰 식별자가 바뀜 | 연결을 멈추고 공유하는 휴대폰을 확인하세요. 그 휴대폰의 현재 코드를 다시 스캔하세요. 휴대폰을 바꿨다면 양쪽 화면에서 새 요청을 대조한 후에만 승인하세요. |
| 휴대폰을 찾지 못함 | Mac이 전용 Wi-Fi에 연결돼 IPv4 주소를 받았는지 확인하세요. 요청이 뜨면 로컬 네트워크 접근을 허용하세요. 자동 검색이 실패하면 **노트북의 모든 앱**을 켜고 공유를 다시 시작하세요. |
| 업데이트 요청이 뜨거나 승인을 확인하지 못함 | Mac과 맞는 휴대폰 앱으로 업데이트하세요. Wi-Fi 게이트웨이가 휴대폰인지 확인하고 기기 코드와 IP를 대조하세요. 휴대폰 등록이나 6자리 코드만으로는 터널이 열리지 않습니다. |
| 차단됐거나 승인 시간이 지남 | 승인은 최대 2분 기다립니다. 차단했다면 먼저 휴대폰에서 그 Mac을 누르고 **차단 해제**를 누르세요. Mac에서 다시 시도하고 새 요청을 대조하세요. |
| 관리자 권한 창이 뜨지 않거나 연결이 끊김 | 휴대폰의 공유 상태와 데이터 한도를 확인하세요. 권한 창을 취소했다면 다시 시도하고 네트워크 도우미를 허용하세요. 연결할 때마다 암호를 묻는다면 시스템 설정 → 일반 → 로그인 항목에서 zRelay의 백그라운드 실행을 허용하세요. Wi-Fi가 끊겼다면 다시 연결하고 새 승인 요청을 확인하세요. Connect는 한 번에 하나만 실행하세요. |

<a id="manual-pairing-ko"></a>

#### Windows·Linux와 터미널에서 등록하기

1. 휴대폰에서 **노트북 → Windows, Linux 또는 카메라 없음**을 누르고 노트북을 그 Wi-Fi에 연결하세요. 눈 모양 기호를 누르면 암호가 보입니다.
2. [데스크톱 앱](#desktop-apps-ko)에서 **연결**을 누르거나 [터미널에서 Connect](#수동-연결)를 실행하세요. 처음에는 같은 화면에 있는 **휴대폰 코드** 12자리를 입력해 휴대폰을 확인하세요. 6자리 코드는 Mac 메뉴 전용입니다.
3. 모든 앱을 쓰려면 양쪽 화면의 기기 코드와 IP를 대조하세요. 둘 다 같을 때만 **한 번 승인**을 누르고, 노트북에서 관리자 권한을 허용하세요.

**관리자 권한은 한 번만 묻습니다.** Mac은 처음에만 묻고 [네트워크 도우미](#mac-helper-ko)를 설치해 둡니다. 연결이 끊겨도 같은 휴대폰이 응답하면 Connect가 자동으로 다시 연결합니다. **연결 해제**를 누르거나 종료할 때까지 권한을 다시 묻지 않습니다. 휴대폰에서 공유를 새로 시작했다면 휴대폰에서 노트북을 다시 승인하세요. 권한 창이 다시 열리는 때는 다른 휴대폰을 등록한 뒤, 그리고 권한을 거절했거나 노트북에 문제가 생긴 뒤 다시 시도할 때뿐입니다.

Connect는 실행할 때마다 새 키를 만들므로 휴대폰이 기억할 수 없습니다. 같은 IP에 이전 승인이 남아 있으면 휴대폰에서 그 노트북을 **차단 → 차단 해제**한 뒤 다시 시도하세요. [Mac 자동 설정](#mac-wi-fi-ko)은 별도의 Mac 키를 사용합니다.

<a id="desktop-apps-ko"></a>

### 데스크톱 앱

ZIP을 받았다면 폴더 전체의 압축을 푸세요. Connect는 한 번에 하나만 실행하세요. 터미널에서 실행 중이면 `q`와 Enter로 종료하고 Mac 자동 설정을 사용 중이면 먼저 해제하세요.

| 플랫폼 | 실행 파일 | 사용 방법 |
|---|---|---|
| macOS 12 이상 | `zRelay.app` | [Mac 메뉴 막대에서 연결하고 휴대폰에서 승인](#approve-mac-ko)하세요. Homebrew Tailscale을 위해 따로 켤 설정은 없습니다. |
| Windows | `zRelay.exe` | **연결**을 누르세요. [Windows 앱](#windows-app-ko)을 참고하세요. Wintun DLL을 같은 폴더에 두세요. |
| Linux | `zrelay` | GTK 3.24 이상이 있는 데스크톱에서 실행하고 [Linux 창](#linux-window-ko)에서 **연결**을 누르세요. 연결 프로그램과 아이콘, 데스크톱 파일을 함께 두세요. |

Wi-Fi를 바꾸기 전에 아래 명령을 실행하세요. Homebrew가 GitHub Releases에서 시스템에 맞는 ZIP을 받아 SHA-256 체크섬을 확인합니다. GitHub 로그인은 필요 없습니다. Windows에서는 Windows 실행 파일 연동을 켠 WSL 2에서 실행하거나 Windows ZIP을 직접 받으세요.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

Homebrew에서 `No available formula` 오류가 나거나 `zwallet`을 추천하면 `brew update`로 탭을 갱신한 다음 설치를 다시 시도하세요. 계속 실패하면 `brew tap-info 2lab-ai/tap`으로 등록된 탭을 확인하세요.

<a id="windows-app-ko"></a>

#### Windows 앱

창에는 상태와 할 일이 보입니다. 연결된 동안에는 노트북에서 휴대폰을 거쳐 인터넷까지 가는 경로도 보이고, 모든 앱으로 연결했다면 휴대폰 응답 시간도 보입니다. 열린 연결로 데이터가 오가는 동안에는 인터넷까지의 선이 실선입니다. 시험용 사이트에는 접속하지 않습니다.

휴대폰에서 **한 번 승인**을 누른 다음 Windows 권한 창에서 `zRelay-Connect`를 허용하세요. 이 권한은 **연결 해제**를 누르거나 앱을 종료할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다. 권한 창이 안 보이면 작업 표시줄에서 깜박이는 방패를 찾으세요.

**끊긴 연결은 자동으로 돌아옵니다.** 권한은 다시 묻지 않습니다. 창에는 **다시 연결 중**이 보이고, 노트북이나 휴대폰 아래에 이유가 나옵니다. 오래 걸리면 **다시 시도**로 기다리는 시간을 줄일 수 있습니다. 휴대폰에서 공유를 새로 시작했다면 휴대폰에서 이 노트북을 다시 승인하세요. Windows가 권한을 다시 묻는 때는 다른 휴대폰을 등록한 뒤, 그리고 권한을 거절했거나 노트북에 문제가 생긴 뒤 **다시 시도**를 누를 때뿐입니다.

창을 닫거나 최소화해도 연결은 유지됩니다. 상태는 알림 영역의 아이콘에 표시됩니다. 아이콘을 누르면 창이 열리고, 오른쪽 클릭하면 연결, 연결 해제, 종료를 고를 수 있습니다. **zRelay 종료**를 누르면 연결을 끊고 네트워크 설정을 되돌립니다. 로그아웃하거나 Windows를 종료할 때도 같습니다. 이를 취소했다면 **연결**을 다시 누르세요.

| 창에 보이는 상태 | 할 일 |
|---|---|
| **휴대폰에서 승인하세요** | 양쪽 화면의 기기 코드와 IP가 같을 때만 휴대폰에서 **한 번 승인**을 누르세요. |
| **휴대폰을 찾지 못함** | 휴대폰에서 공유를 켜고 노트북을 그 Wi-Fi에 연결하세요. 휴대폰을 바꿨다면 **다른 휴대폰 등록**을 누르세요. |
| **다시 연결 중** 또는 **연결 중** | 처음에는 기다리면 됩니다. 계속되면 휴대폰이 가까이 있고 공유 중인지 확인하세요. |
| **네트워크 경로를 설정하지 못함** 또는 **DNS를 설정하지 못함** | 휴대폰 Wi-Fi 연결을 유지하세요. 제목 아래의 안내를 확인한 뒤 **다시 시도**를 누르세요. VPN이 경로를 사용한다면 허용되는 경우에만 잠시 연결을 해제하세요. |
| **네트워크 어댑터가 시작되지 않음** | ZIP의 파일을 모두 한 폴더에 두고 다른 VPN을 끄세요. |
| **휴대폰 데이터 한도 도달** 또는 **휴대폰에서 승인할 수 없음** | 데이터 한도를 늘리거나 **모든 앱**을 켜고 공유를 다시 시작하세요. 노트북이 바뀐 설정을 자동으로 알아차립니다. |
| **승인을 확인하지 못함** | 이 IP에 이전 승인이 남아 있을 수 있습니다. 휴대폰에서 이 노트북을 **차단**했다가 **차단 해제**한 뒤 새 요청을 승인하세요. |
| **휴대폰에서 차단됨** | 휴대폰의 zRelay에서 이 노트북의 **차단 해제**를 누른 뒤 **다시 시도**하세요. |
| **Windows 권한 필요** 또는 **노트북 설정이 끝나지 않음** | **다시 시도**를 누르고 Windows가 물으면 `zRelay-Connect`를 허용하세요. |
| **네트워크 설정 복구를 확인하지 못함** | **다시 시도**를 누르세요. 아직 확인하는 중이면 버튼이 **zRelay 종료**이고, 종료해도 확인은 계속됩니다. zRelay 없이도 인터넷이 안 되면 Windows를 다시 시작하세요. |

**Windows 경로 코드** · 문제가 반복되면 대괄호 안의 코드만 알려주세요. 예를 들어 `[R05 IF23]`은 23번 어댑터의 다른 VPN이 이 노트북의 인터넷을 쓰고 있다는 뜻입니다. PowerShell에서 `Get-NetAdapter -IncludeHidden -InterfaceIndex 23`의 23을 표시된 번호로 바꿔 실행하면 어떤 어댑터인지 알 수 있습니다. E 뒤의 숫자는 Windows 오류 번호입니다. 임시 어댑터는 오류가 표시될 때 이미 종료돼 조회되지 않을 수 있습니다.

| 코드 | zRelay가 확인하거나 설정하던 항목 |
|---|---|
| R01–R02 | Wi-Fi 연결과 휴대폰으로 가는 경로 |
| R03–R04 | Wintun 어댑터와 Windows 경로 목록 |
| R05–R06 | 기본 경로 또는 나뉜 기본 경로로 인터넷을 쓰는 VPN |
| R07 | 임시 어댑터에 이미 설정된 DNS |
| R08–R09 | IPv4 또는 IPv6 사용 가능 여부 |
| R10–R11 | MTU를 포함한 IPv4 또는 IPv6 설정 |
| R12–R13 | 임시 IPv4 또는 IPv6 주소 |
| R14–R15 | IPv4 또는 IPv6 경로 추가 |
| R16 | 두 DNS 서버로 가는 트래픽이 모두 터널을 사용하는지 여부 |
| R17 | 연결 중에 어댑터가 멈춤. zRelay가 스스로 다시 연결합니다 |

Hyper-V 스위치나 인터넷에 쓰이지 않는 가상 어댑터는 켜 두어도 됩니다. 노트북에서 IPv6를 꺼 두었다면 IPv4만 연결합니다. IPv6 기본 경로만 다른 가상 어댑터에 있다면 IPv6는 휴대폰을 거치지 않고 그 어댑터를 계속 사용합니다.

점검 중 웹이 필요하다면 zRelay를 종료하고 [PAC 주소](PROXY-SETUP.ko.md#pac-주소로-연결하기)를 쓰세요. 모든 앱을 다시 연결하기 전에 프록시 설정을 원래대로 복원하세요.

CLI는 `zrelay-connect`로 실행할 수 있습니다. Mac Wi-Fi 자동 설정 스크립트는 ZIP에 있습니다.

<a id="linux-window-ko"></a>

#### Linux 창

창에는 상태가 보이고, 할 일이 있으면 그 내용이 한 문장으로 나옵니다. 모든 앱으로 연결된 동안에는 휴대폰 응답 시간과, 노트북에서 휴대폰과 인터넷까지의 경로도 표시합니다. 주황색이나 빨간색 기호는 연결이 느려지거나 끊긴 곳입니다. 열린 연결로 데이터가 오가지 않으면 인터넷 기호는 회색입니다. 시험용 사이트에는 접속하지 않습니다. 노트북 설정이 실패하면 **자세히**에서 노트북에 필요한 것을 볼 수 있습니다.

노트북에 인터넷이 없다고 나와도 휴대폰 Wi-Fi 연결을 유지하세요.

휴대폰에서 **한 번 승인**을 누르세요. 창에 **zRelay-Connect를 허용하세요**가 보이면 시스템 창에 관리자 암호를 입력하세요. 허용한 권한은 **연결 해제**를 누르거나 창을 닫을 때까지 유지되고, 이 휴대폰에 다시 연결할 때도 적용됩니다. 암호 창이 안 보이면 다른 창 뒤에 있는지 확인하세요.

**끊긴 연결은 자동으로 돌아옵니다.** 암호는 다시 묻지 않습니다. 창에는 **다시 연결 중**이라고 나오고, 문제가 생긴 곳을 알면 거기에 이유가 표시됩니다. 오래 걸리면 **다시 시도**로 기다리는 시간을 줄일 수 있습니다. 휴대폰에서 공유를 새로 시작했다면 휴대폰에서 이 노트북을 다시 승인하세요. 암호를 다시 묻는 때는 다른 휴대폰을 등록한 뒤, 그리고 암호 입력을 취소했거나 노트북에 문제가 생긴 뒤 **다시 시도**를 누를 때뿐입니다.

**창을 닫으면 연결이 끝납니다.** 창은 네트워크 설정을 되돌린 뒤에 닫힙니다. 연결을 유지하려면 창을 열어 두세요.

| 창에 보이는 상태 | 할 일 |
|---|---|
| **휴대폰에서 승인하세요** | 양쪽 화면의 기기 코드와 IP가 같을 때만 휴대폰에서 **한 번 승인**을 누르세요. |
| **휴대폰을 찾지 못함** | 휴대폰에서 공유를 켜고 노트북을 그 Wi-Fi에 연결하세요. 휴대폰을 바꿨다면 **다른 휴대폰 등록**을 누르세요. |
| **느림** | 휴대폰의 zRelay에서 **화면을 켠 채 어둡게**를 켜거나 휴대폰을 더 가까이 두세요. |
| **다시 연결 중** | 처음에는 기다리면 됩니다. 계속되면 휴대폰이 가까이 있고 공유 중인지 확인하세요. |
| **네트워크 경로를 설정하지 못함** | 다른 VPN을 끄세요. 노트북은 계속 시도합니다. **다시 시도**를 누르면 기다리는 시간이 줄어듭니다. |
| **DNS를 설정하지 못함** | systemd-resolved와 로컬 DNS 스텁을 켜고 다른 VPN을 끄세요. 노트북은 계속 시도합니다. |
| **네트워크 어댑터가 시작되지 않음** | 다른 VPN과 따로 실행 중인 zRelay를 종료하세요. `/dev/net/tun`이 있는지도 확인하세요. |
| **휴대폰 데이터 한도 도달** 또는 **휴대폰에서 승인할 수 없음** | 데이터 한도를 늘리거나 **모든 앱**을 켜고 공유를 다시 시작하세요. 노트북이 바뀐 설정을 자동으로 알아차립니다. |
| **승인을 확인하지 못함** | 이 IP에 이전 승인이 남아 있을 수 있습니다. 휴대폰에서 이 노트북을 **차단**했다가 **차단 해제**한 뒤 새 요청을 승인하세요. |
| **휴대폰에서 차단됨** | 휴대폰의 zRelay에서 이 노트북의 **차단 해제**를 누른 뒤 **다시 시도**하세요. |
| **관리자 암호 필요** 또는 **노트북 설정이 끝나지 않음** | **다시 시도**를 누르고 관리자 암호를 입력하세요. 또 실패하면 [준비 사항](#수동-연결)을 확인하세요. |
| **네트워크 설정 복구를 확인하지 못함** | **다시 시도**를 누르세요. 아직 확인하는 중이면 버튼이 **zRelay 종료**이고, 종료해도 확인은 계속됩니다. zRelay 없이도 인터넷이 안 되면 노트북을 다시 시작하세요. |

<a id="mac-status-ko"></a>

### Mac 메뉴 막대

메뉴 막대에 zRelay 기호와 왕복 시간(ms)이 표시됩니다. 확인할 일이 생기면 숫자 대신 짧은 표시가 나옵니다. 누르면 전체 상태를 볼 수 있습니다. VoiceOver로 연결 상태와 구간별 최근 결과를 들을 수 있습니다.

| 기호 옆 표시 | 뜻 |
|---|---|
| 숫자 | 휴대폰까지의 최근 왕복 시간입니다. Tailscale 기기를 선택했다면 그 기기까지의 시간입니다. 1초 이상은 `s`로 표시합니다. |
| `>3 s` | 지금 보낸 ping을 3초 넘게 기다리고 있습니다. |
| × | 휴대폰이나 선택한 기기가 최근 확인에 응답하지 않았습니다. |
| – | 최근 결과가 없습니다. |
| 삼각형과 휴대폰 | 휴대폰이 두 번 연속 응답하지 않았습니다. 계속 확인합니다. |
| 삼각형과 지구본 | 인터넷이 응답하지 않거나 로그인이 필요합니다. |
| 삼각형과 점 격자 | Tailscale 연결이 끊겼거나 선택한 기기가 계속 응답하지 않습니다. |
| 삼각형 | 연결이 멈췄습니다. 메뉴에서 이유를 확인하세요. |
| 열쇠 | 휴대폰에서 이 Mac을 승인하세요. |
| 점 세 개 | 휴대폰을 찾거나 연결하는 중입니다. |
| 둥근 화살표 | 자동으로 다시 연결하거나 연결 상태를 확인하는 중입니다. |

기호만 흐리게 보이면 연결되지 않은 상태입니다.

**메뉴 읽기** · 맨 위 줄에서 연결이 정상인지 확인하세요. 할 일이 있으면 한 문장으로 나옵니다. 가장 큰 숫자가 현재 왕복 시간이고 옆에 최근 응답이 나옵니다. 그 아래에는 **휴대폰**, **인터넷**, **Tailscale**이 통신이 지나가는 순서대로 있습니다. 초록색은 정상, 주황색은 확인 필요, 빨간색은 응답 없음, 회색은 확인 전입니다.

**연결이 끊기면** 휴대폰이 돌아오는 대로 zRelay가 자동으로 다시 연결합니다. **연결 해제**를 누르거나 앱을 종료하기 전까지 같은 휴대폰이면 버튼을 누를 필요가 없습니다. 휴대폰에서 공유를 새로 시작했다면 휴대폰에서 이 Mac을 다시 승인하세요. 휴대폰이 연결을 거절하거나 macOS 권한 창을 취소하면 재시도를 멈추고 이유를 표시합니다.

**다시 시도** · 터널이 연결된 동안 **다시 시도**를 누르면 터널을 새로 만듭니다. 휴대폰, 인터넷, Tailscale, 선택한 기기가 응답하지 않거나 느리면 메뉴 맨 위로 올라옵니다.

<a id="mac-helper-ko"></a>

**네트워크 도우미**는 zRelay가 연결된 동안 경로와 DNS를 설정합니다. 처음 연결할 때 관리자 암호로 설치합니다. 그 뒤로는 다시 연결하거나 Mac을 재시동하거나 앱을 업데이트해도 암호를 묻지 않습니다. 새 버전에서 도우미 자체를 바꿔야 할 때만 한 번 다시 묻습니다. 휴대폰 식별자가 바뀌면 저장한 휴대폰을 교체할지 암호 없이 묻습니다. 앱을 지워도 도우미는 남습니다. 제거하려면 앱을 지우기 전에 연결을 해제하고 아래 명령을 실행하세요. 다음에 연결하면 다시 설치합니다.

```sh
sudo zrelay-connect --network-remove
```

Homebrew로 설치하지 않았다면 `zrelay-connect` 대신 `/Applications/zRelay.app/Contents/Resources/zRelay-Connect`나 앱을 둔 위치의 경로를 쓰세요.

**기기 확인** · Homebrew Tailscale이 실행 중일 때 **Tailscale → 기기 선택…**에서 이름을 고르거나 `100.64.0.0/10` 범위의 Tailscale IPv4 주소를 입력하고 **ping 시작**을 누르세요. 약 5초마다 ICMP 요청을 보냅니다. 앞선 검사가 진행 중이면 끝날 때까지 기다립니다. 응답을 받으면 경로를 별도로 확인해 직접 연결인지 **DERP** 서버를 거치는지 그 지역과 함께 표시합니다. 두 검사 사이에 경로가 바뀔 수 있습니다. 기기 응답만으로는 인터넷 접속 여부나 사용한 회선을 알 수 없습니다. **Tailscale → ping 중지**나 **zRelay 종료**를 누르면 선택과 기록이 지워집니다. zRelay 연결만 해제하면 검사는 계속됩니다.

**인터넷 확인** · 연결된 동안 메뉴의 **네트워크 및 ping 새로 고침**이나 상세 창의 **새로 고침**을 누르면 Google과 Cloudflare에 HTTPS HEAD 요청을 보냅니다. 앱을 시작할 때 **HTTPS 자동 확인**은 꺼져 있습니다. 켜면 30초마다 요청합니다. 두 곳 모두 HTTP 204가 오면 인터넷이 초록색이 됩니다. 한 곳만 성공하면 **일부만 응답**으로 표시합니다. 리디렉션은 로그인이 필요하다는 신호일 수 있습니다. 모바일 데이터를 사용할 수 있습니다. [개인정보 처리방침](../PRIVACY.md#zrelay-개인정보-처리방침)

**네트워크 상세 정보…**에서 최근 10회 측정값과 평균, 인터페이스와 경로, TCP·UDP 연결 수, 속도와 누적 통신량, 두 사이트의 HTTPS 결과를 확인하세요. 평균은 응답이 온 경우만 계산합니다. 시간 초과는 ×로, 결과가 없는 시도는 점으로 표시합니다. 막대그래프 위에 포인터를 올리면 측정한 시각이 나옵니다. 오래된 값은 사라집니다. 휴대폰은 9초, Tailscale은 25초, 선택한 기기는 35초, 인터넷은 45초입니다. Finder나 Spotlight에서 `zRelay.app`을 다시 열어도 이 창이 나옵니다.

**구간 비교** · 휴대폰 응답은 빠른데 인터넷이 느리면 모바일 통신망이 느린 것입니다. 큰 업로드를 잠시 멈추거나 휴대폰을 신호가 더 잘 잡히는 곳으로 옮기세요. 선택한 기기만 느리면 경로를 확인하고 다른 기기와 비교하세요. 둘 다 느리면 Wi-Fi를 확인하고 휴대폰 화면을 켰을 때와 잠갔을 때의 응답 시간을 비교하세요.

**Tailscale**은 zRelay가 임시 IPv4 기본 경로를 유지하는 동안 휴대폰을 거칩니다. zRelay는 연결할 때마다 이 경로를 요청하고, Tailscale은 상태만 읽을 뿐 설정을 바꾸지 않습니다. 이더넷 같은 다른 연결이 기본 경로를 쓰고 있으면 메뉴의 **Tailscale** 옆에 **다른 연결 사용**이 표시됩니다. **Tailscale → 제어 경로 검사…**는 이 경로를 쓰는 동안 나타납니다.

**카메라 영역이 있는 Mac**에서는 메뉴 막대 자리가 부족할 수 있습니다. 항목이 가려졌다고 macOS가 알리면 숫자를 빼고 기호만 표시합니다. 기호까지 가려지면 카메라 영역 바로 아래에 작게 표시합니다. 메뉴에서 **카메라에 가리면 아래에 표시**를 꺼도 됩니다. 둘 다 보이지 않으면 `zRelay.app`을 다시 열어 상세 창의 **메뉴** 버튼을 사용하세요.

### 모든 앱

zRelay용으로 바꾼 프록시나 PAC 설정을 먼저 원래대로 돌리세요. 이 모드에는 프록시가 필요 없습니다. 꺼져 있다면 **설정 → 연결할 수 있는 기기 → 노트북의 모든 앱**을 켜고 **저장**을 누른 뒤 공유를 종료하고 다시 시작하세요. 이 스위치는 **프록시 자동 검색**과 **TCP·UDP와 ping**을 함께 켭니다. 끄면 노트북에서 웹만 쓸 수 있습니다. 공유 범위가 바뀌면 안내를 다시 보여 줍니다.

<a id="mac-wi-fi-ko"></a>

#### Mac 자동 설정

**로그인할 때 자동으로 연결하려면** 메뉴 막대 앱의 연결을 해제하고 휴대폰의 안내 페이지에서 ZIP을 받으세요. 등록한 휴대폰의 Wi-Fi에 접속하면 Connect가 연결합니다. macOS의 캡티브 포털 감지나 자동 프록시 인식은 필요 없습니다.

1. **Connect를 계속 쓸 폴더에 두세요.** 휴대폰의 전용 Wi-Fi에 연결한 뒤 검증한 Mac용 ZIP을 `~/Applications` 같은 로컬 폴더에 푸세요. 파일을 함께 두고 옮기지 마세요. [로그인 시 브라우저 자동 실행](#로그인할-때-자동-실행하기)을 켜 뒀다면 먼저 작업을 저장하고 Connect 폴더에서 `./zRelay-Connect -autostart disable`을 실행하세요.
2. **휴대폰을 등록하세요.** `zRelay.command`를 열고 **자동 설정**을 선택하세요. 처음에는 **휴대폰 코드** 12자리를 입력하세요. 코드는 휴대폰의 **노트북 → Windows, Linux 또는 카메라 없음**에 있습니다.
3. **Mac을 등록하세요.** 휴대폰에 **Mac이 연결을 요청해요**가 뜨면 IP와 기기 코드(예시 `AAAA-BBBB-CCCC`)를 두 화면에서 대조하세요. 둘 다 같을 때만 **이 Mac 기억**을 선택하고 **기억하고 승인**을 누르세요. **한 번 승인**은 이번 공유에만 적용됩니다.
4. **연결을 허용하세요.** 처음 연결할 때 macOS 권한 창이 뜨면 관리자 암호로 [네트워크 도우미](#mac-helper-ko) 설치를 승인하세요. 관리자 암호는 macOS 권한 창에만 입력하세요. Connect는 이 암호를 받거나 저장하지 않습니다.

**다음부터는** **노트북의 모든 앱**을 켠 채 공유를 시작하고 Mac을 그 Wi-Fi에 연결하세요. [저장된 Wi-Fi](#암호와-화면-잠금)를 사용하고 Mac의 Wi-Fi 자동 연결을 켜 두면 편합니다. 처음 설정할 때와 Mac 사용자 로그인 시에 사용자별 LaunchAgent가 실행되어 연결을 기다립니다. Connect가 등록한 휴대폰의 서명을 확인하고, 휴대폰이 등록한 Mac의 서명을 확인해 해당 IP를 승인합니다. 통신이 없어 승인이 만료되면 그 공유 중에는 Mac을 다시 승인하세요.

**재시도하거나 해제하려면** `zRelay.command`를 다시 열고 **다시 연결**, **자동 해제**, **취소** 중 하나를 선택하세요. Mac에서 자동 설정을 해제해도 휴대폰에는 등록 정보가 남습니다. 휴대폰에서 **설정 → 기억한 Mac → 잊기**를 누르면 등록 정보가 삭제되고 현재 연결도 종료됩니다. 기억한 Mac을 **차단**해도 마찬가지입니다.

**연결되지 않으면** 휴대폰에서 **노트북의 모든 앱**이 켜져 있는지, Mac의 Wi-Fi와 등록 상태가 맞는지 확인하세요. Mac의 시스템 설정에서 로컬 네트워크 권한과 로그인 항목을 확인하고 작업을 저장한 뒤 **다시 연결**을 시도하세요. Mac용 파일에는 Apple 공증이 없습니다. macOS가 실행을 차단하면 보안 설정을 유지하고 [PAC로 웹에 접속](#웹-프록시)하세요.

#### 수동 연결

Mac에서 자동 설정을 사용 중이라면 먼저 `zRelay.command`를 다시 열고 **자동 해제**를 선택하세요.

| 노트북 | ZIP 압축을 푼 뒤 실행하는 방법 | 준비 사항 |
|---|---|---|
| macOS | `zRelay.command`에서 **이번만**을 선택하거나 `./zRelay-Connect` 실행 | 시스템 권한 요청 승인 |
| Windows | PowerShell에서 `.\zRelay-Connect.exe` 실행 | Windows 10 버전 2004 이상. 동봉한 Wintun 파일과 실행 파일을 같은 폴더에 두고 사용자 계정 컨트롤(UAC) 요청을 승인하세요. |
| Linux | `./zRelay-Connect` 실행 | IPv6를 켜고 `pkexec`, `iproute2`, `resolvectl`, systemd-resolved의 로컬 DNS 스텁을 준비하세요. |

1. 위 표에 따라 Connect를 실행하세요. 처음에는 [휴대폰 코드 12자리](#manual-pairing-ko)를 입력하세요. Connect가 휴대폰 응답의 서명을 확인합니다.
2. 기기 코드와 IP를 휴대폰의 요청과 대조하고 **한 번 승인**을 누르세요. 노트북에서 관리자 권한을 허용하세요. 이 권한은 종료할 때까지 유지되며, Mac에서는 처음 한 번만 필요합니다. **모든 앱 연결 완료**가 뜨면 Connect를 켜 두세요.
3. 연결이 끊기면 Connect가 이유를 한 번 알리고 자동으로 다시 연결합니다. 노트북이 원인이라면 위 준비 사항과 다른 VPN 경로를 확인하세요. Connect는 계속 시도합니다. 바로 시도하고 싶거나 Connect가 기다리고 있으면 `r`과 Enter를 누르세요.
4. 종료할 때는 `q`와 Enter를 누르세요. Connect가 임시 경로와 DNS 설정을 정리하면 휴대폰에서 **공유 종료**를 누르세요. 노트북 한 대만 끊으려면 휴대폰에서 그 노트북을 누르고 **차단**을 누르세요.

#### ping과 Tailscale

자동 설정이나 수동 연결을 마친 뒤 다음 순서로 확인하세요. 휴대폰 연결만 시험하려면 노트북에서 다른 인터넷 연결을 끄고 휴대폰에서 해당 노트북의 사용량 변화를 확인하세요.

1. `curl -I https://example.org`로 DNS와 HTTPS를 확인하세요. Windows PowerShell에서는 `curl.exe`를 사용하세요. `ping 1.1.1.1`로 공인 주소의 ICMP Echo를 확인하세요. 일부 회선은 Echo를 차단합니다.
2. Tailscale을 쓴다면 기본 경로 충돌을 피하도록 종료 노드(Exit node)를 끄고 모든 앱 연결을 마친 뒤 Tailscale을 시작하세요. Tailscale CLI에서 `tailscale status`로 온라인 기기를 찾고 아래 `PEER`를 해당 기기의 Tailscale IP로 바꾸세요.
3. `tailscale ping --until-direct=false --c=3 PEER`로 직접 연결인지 다른 서버를 거치는지 확인하세요. `tailscale ping --tsmp --c=2 PEER`로 WireGuard 통신을, `ping PEER`로 운영체제의 Echo 응답을 확인하세요. 마지막 검사는 상대 기기의 방화벽이나 네트워크 접근 정책이 차단할 수 있습니다. [Tailscale 연결 진단](https://tailscale.com/docs/reference/troubleshooting/network-configuration/tcp-connection-two-devices)

**Homebrew Tailscale을 쓰는 Mac**에서 웹은 열리는데 제어 서버에 연결하지 못하면 수동으로 실행한 Connect에서 `q`와 Enter를 눌러 종료하세요. **노트북의 모든 앱**을 켜 둔 채 압축을 푼 폴더에서 `zRelay-Tailscale.command`를 열거나 `./zRelay-Connect -lang ko -mac-primary`를 실행한 뒤 임시 IPv4 기본 경로 적용을 승인하세요. 등록한 휴대폰이 현재 Wi-Fi 게이트웨이일 때만 작동합니다. 휴대폰과의 통신은 Wi-Fi로 유지하며 종료하면 임시 기본 경로를 해제합니다. 이 옵션에서는 자동으로 다시 연결하지 않습니다. 끊긴 뒤에는 `r`과 Enter를 누르세요. Tailscale 재시작, 로그인, 계정 전환은 수행하지 않습니다. 연결 중 `Check.command`를 여세요. `SystemDial connected=true`이면 제어 서버 TCP 연결에 성공한 것입니다. 로그인과 기기 간 통신은 별도로 확인해야 합니다. 로그인이 필요하다고 표시되면 새 로그인을 시작하기 전에 `tailscale switch --list`로 저장된 계정을 확인하세요. 일반 모드로 돌아가려면 종료하고 옵션 없이 다시 실행하세요.

상대 기기가 응답해도 어느 인터넷 회선을 썼는지는 따로 확인해야 합니다. macOS의 Tailscale 앱은 [특정 인터페이스로 통신 경로를 고정](https://github.com/tailscale/tailscale/issues/21198)할 수 있습니다. 실제 Mac에서 zRelay를 통한 Tailscale 연결은 아직 검증하지 않았습니다.

#### 연결 범위

Connect는 가상 인터페이스(TUN)를 통해 공인 IPv4 및 IPv6(`2000::/3`) 목적지로 나가는 TCP·UDP 1~65535번 포트와 ICMP Echo를 전달합니다. 웹 설정과 관계없이 80번과 443번도 포함합니다. Cloudflare DNS(`1.1.1.1`, `1.0.0.1`)를 설정하며, 앱 자체 DNS 설정이나 더 구체적인 경로가 우선할 수 있습니다. VPN 암호화를 추가하지 않으므로 자체 암호화를 지원하는 앱을 사용하세요.

양쪽이 지원하면 **모든 앱**에서 같은 노트북 출발지 포트와 IP 버전으로 여러 공인 목적지에 보낸 UDP 통신이 휴대폰 소켓 하나를 함께 쓸 수 있습니다. 휴대폰은 실제로 요청한 주소와 포트에서 온 응답만 받습니다. 그 외에는 개별 소켓을 쓸 수 있습니다. 통신사가 공인 포트를 바꾸거나 UDP를 차단할 수 있어 Tailscale 직접 연결을 보장할 수 없습니다.

노트북에서 보낸 ping의 데이터는 노트북에 남습니다. 휴대폰이 실제 대상에서 일치하는 Echo 응답을 받은 경우에만 Connect가 응답합니다. 원시 IP 패킷 전달, traceroute, 외부에서 들어오는 포트 개방은 지원하지 않습니다. [연결 원리](HOW-IT-WORKS.ko.md#모든-앱)

### 웹 프록시

원래 프록시 설정을 기록한 뒤 안내 페이지에서 `/proxy.pac`로 끝나는 PAC 주소를 복사해 아래 경로에 입력하세요. 수동 설정을 선택했다면 HTTP 및 HTTPS 프록시 서버에 휴대폰의 IP와 포트를 입력하세요. 한 번에 한 가지 방법만 쓰세요. 휴대폰에서 노트북 IP를 대조하고 **웹 승인**을 누르세요.

| 운영체제 | PAC 주소를 입력할 위치 |
|---|---|
| macOS | 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → 자동 프록시 구성 |
| Windows | 설정 → 네트워크 및 인터넷 → 프록시 → 설정 스크립트 사용 |
| Linux(GNOME) | 네트워크 → 네트워크 프록시 → 자동 |

새 HTTPS 사이트를 열어 연결을 확인하세요. 웹 프록시의 초기 설정은 HTTPS 443번과 HTTP 80번입니다. 저장된 설정은 유지됩니다. 일반 HTTP는 요청과 응답 내용이 노출될 수 있습니다. HTTPS만 공유하려면 **설정 → 고급**에서 **HTTP · 80**을 끄고 저장한 뒤 공유를 다시 시작하세요. 전용망의 안내 페이지는 계속 열립니다. 웹 승인으로 다른 포트나 UDP, ping은 허용되지 않습니다.

**사용을 마치면** 휴대폰에서 **공유 종료**를 누르고 노트북의 프록시 설정을 원래대로 복원하세요. 한 기기만 끊으려면 휴대폰에서 그 기기를 누르고 **차단**을 누르세요. 같은 IP가 다른 기기에 배정될 수 있으니 사용하지 않는 주소는 차단하세요.

### 포트 전달

1. **설정 → 고급**에서 **프록시 자동 검색**을 끄고 **TCP·UDP와 ping**을 켜세요. 저장한 뒤 공유를 다시 시작하세요. 노트북에서 전용 Wi-Fi에 연결하고 **노트북 접속 주소**를 여세요.
2. 다운로드 전에 휴대폰에서 대기 중인 노트북 IP를 대조하고 **노트북 수동 승인… → 모든 포트 허용**을 누르세요. 이 IP에 공인 주소의 모든 TCP·UDP 포트와 ping을 허용합니다. 이미 **웹 승인**을 눌렀다면 그 노트북을 차단했다가 차단 해제하고 새 요청에 답하세요. 필요하면 ZIP을 받아 검증하세요. 아래 명령에는 휴대폰 등록이 필요 없습니다.
3. `192.168.49.1:8787`을 휴대폰에 표시된 주소와 포트로 바꾸세요. 네트워크를 옮기기 전에 **Ctrl+C**로 종료하세요. 터미널 창마다 명령을 하나씩 실행하세요. `ssh.example.org`는 본인 서버로 바꾸세요. Windows에서는 실행 파일 이름으로 `.\zRelay-Connect.exe`를 사용하세요.

```sh
./zRelay-Connect -relay 192.168.49.1:8787 -tcp 2222=ssh.example.org:22
./zRelay-Connect -relay 192.168.49.1:8787 -udp 1053=1.1.1.1:53
./zRelay-Connect -relay 192.168.49.1:8787 -ping 1.1.1.1
```

다른 창에서 `ssh -p 2222 user@127.0.0.1` 또는 `dig @127.0.0.1 -p 1053 example.org`로 시험하세요. TCP는 HTTP CONNECT 지원 앱에서 직접 연결할 수도 있습니다. 로컬 프로그램은 누구나 전달 포트를 사용할 수 있습니다. 별도 암호화가 없으므로 자체 암호화를 지원하는 앱을 사용하세요.

ping은 휴대폰에서 허용된 첫 주소로 ICMPv4 또는 ICMPv6 Echo를 한 번 보냅니다. 왕복 시간에는 노트북 Wi-Fi와 DNS 조회 시간이 포함되지 않습니다. 시스템 경로와 기본 ping 명령은 바뀌지 않습니다. HTTP 403은 설정·승인·한도, 502는 목적지나 소켓 사용 불가, 504는 2초 안에 일치하는 응답을 받지 못했다는 뜻입니다. 단말이나 통신망이 Echo를 차단할 수 있으므로 시간 초과만으로 서버 장애를 판단할 수 없습니다.

전달 명령 하나당 127.0.0.1의 한 포트와 공인 목적지 하나를 연결합니다. IPv6는 `1053=[2606:4700:4700::1111]:53`처럼 대괄호로 묶으세요. UDP는 송신자별로 로컬 TCP 터널을 열며 90초간 사용하지 않으면 닫힙니다. 최대 64개 송신자와 0~65,507바이트 메시지를 지원합니다. 대기열이 가득 차면 패킷을 버립니다. Wi-Fi에서 손실이 발생하면 후속 패킷도 지연될 수 있습니다. 로컬 포트를 지정할 수 없는 앱에는 [모든 앱](#모든-앱)을 사용하세요.

### 전용 브라우저 자동 설정

**zRelay Connect**는 macOS, Windows, Linux에서 Chrome 또는 Edge 전용 창에 프록시를 설정합니다. Linux에서는 Chromium도 지원합니다. 임시 브라우저 프로필을 사용하고 시스템 프록시 설정은 유지합니다. PAC나 수동 설정을 사용했다면 원래 설정으로 복원한 뒤 전환하세요.

1. **웹만 공유하세요.** 휴대폰의 **설정 → 연결할 수 있는 기기**에서 **노트북의 모든 앱**을 끄세요. **고급**의 **프록시 자동 검색**과 **연결 안내 자동 열기**는 켜 두고 저장하세요. 이미 공유 중이라면 다시 시작하세요. 자동 검색을 켜면 이 Wi-Fi에 연결된 기기가 승인 전에도 앱 설치별 공개 키를 요청할 수 있습니다.
2. **Connect를 받으세요.** [휴대폰에서 내려받고](PROXY-SETUP.ko.md#휴대폰에서-connect-받기) ZIP을 검증하세요. 로컬 다운로드는 암호화되지 않습니다.
3. **Connect를 실행하세요.** 계속 사용할 폴더에 압축을 풀고 그 폴더에서 터미널을 열어 아래 명령을 실행하세요. 노트북용 파일에는 Apple 공증과 Windows 게시자 서명이 없습니다. 실행이 차단되면 보안 설정을 유지하고 PAC를 사용하세요.
4. **터미널에서 등록하세요.** 처음 등록할 때 휴대폰의 12자리 코드를 입력하세요. Connect가 응답의 서명을 확인합니다. 승인 요청이 뜨면 노트북 IP를 대조해 **웹 승인**을 누르세요. 전용 브라우저에는 터미널을 사용하세요.

| macOS 또는 Linux 터미널 | Windows PowerShell |
|---|---|
| `./zRelay-Connect -lang ko` | `.\zRelay-Connect.exe -lang ko` |

**안내 페이지가 안 열리면** **고급**의 두 항목을 확인하고 설정을 바꿨다면 공유를 다시 시작하세요. Connect에서 `r`과 Enter로 재시도하거나 전용 창에 휴대폰이 표시한 주소를 입력하세요. Linux에서는 Chrome, Chromium 또는 Edge를 `/usr/bin`에서 실행할 수 있는지 확인하세요.

**Mac의 자동 프록시 인식**은 네트워크를 통해 설정 파일을 찾습니다. zRelay는 로컬 80번 포트를 쓸 수 있으면 `/wpad.dat`를 제공하지만 네트워크의 자동 검색 설정은 바꾸지 않습니다. Mac에서 파일을 찾지 못하면 [PAC 주소를 입력](PROXY-SETUP.ko.md#pac-주소로-연결하기)하거나 Connect를 사용하세요. 두 방법 모두 80번 포트 없이 작동합니다.

### 로그인할 때 자동 실행하기

**아래 명령은 macOS와 Windows에서 전용 브라우저를 자동으로 엽니다.** 모든 앱을 사용하려면 브라우저 자동 시작을 해제한 뒤 [Mac 자동 설정](#mac-wi-fi-ko) 또는 수동 연결을 사용하세요.

브라우저를 자동 실행하려면 휴대폰을 등록한 뒤 **실행 중인 Connect 터미널**에 **`login on`**을 입력하고 Enter를 누르세요. `login status`로 확인하고 `login off`로 해제하세요. 세 명령 모두 현재 창을 유지하며, 터미널에서 일반 브라우저 모드로 직접 실행했을 때만 작동합니다.

다음 로그인부터 Connect가 등록한 휴대폰의 Wi-Fi를 기다렸다가 전용 브라우저를 엽니다. 실행 파일을 옮기지 마세요. 노트북에서 Wi-Fi 자동 연결도 켜 두면 편합니다. 공유를 다시 시작하면 IP를 새로 승인해야 합니다.

이미 로그인 시 자동으로 시작했다면 별도 터미널에서 [운영체제별 명령표](#start-at-login)를 사용하세요. `status`는 상태 확인, `reconnect`는 창 재연결, `stop`은 이번 로그인 동안 종료, `disable`은 종료와 자동 시작 해제입니다. **전용 창이 닫히기 전에 작업을 저장하세요.** 수동 실행이나 `-system`, `-restore`, `-forget`을 사용하려면 먼저 자동 실행 중인 Connect를 종료하세요.

### 암호와 화면 잠금

**설정 → Wi-Fi 이름과 암호**에서 **Android 임시 핫스팟 사용**을 꺼 두면 같은 이름과 암호를 계속 씁니다. 암호는 휴대폰에 암호화해 저장합니다. 그대로 쓰려면 입력란을 비워 두세요. 바꾸려면 **새 암호 만들기 → 저장**을 누르세요. 그 뒤에는 기기마다 새 암호로 다시 연결해야 합니다.

직접 정하는 이름은 영문·숫자·기호 1~32자, 암호는 8~63자입니다. 이름이 `DIRECT-`와 영문·숫자 두 글자로 시작하지 않으면 앞에 `DIRECT-zR-`가 붙고 32자까지 잘릴 수 있습니다. 화면에 나온 이름을 쓰세요.

전용 Wi-Fi가 열리지 않을 때만 임시 핫스팟을 켜고 공유를 다시 시작하세요. Android가 매번 새 이름과 암호를 정합니다. 끄면 저장된 Wi-Fi로 돌아갑니다.

<a id="steady-speed-ko"></a>

#### 휴대폰을 두고 쓸 때 속도 유지하기

휴대폰 화면이 꺼지면 연결이 느려질 수 있습니다. **화면을 켠 채 어둡게**를 켜면 화면이 꺼지지 않아 이런 속도 저하를 막습니다. 처음에는 꺼져 있습니다. **설정 → 속도와 배터리**에서 켜세요. 바로 적용되고 공유가 끝나면 함께 끝납니다.

20초 동안 누르지 않으면 화면이 거의 검게 바뀌지만 꺼지지는 않습니다. 누르면 돌아옵니다. 그동안 휴대폰은 잠기지 않으며, 화면을 끌 때보다 배터리를 더 씁니다.

#### 화면 잠금과 복구

화면을 잠그면 Android가 Wi-Fi Direct 정보를 숨길 수 있습니다. 같은 인터페이스와 주소, 프록시가 살아 있으면 zRelay는 공유를 유지합니다. 다시 확인하는 동안 진행 중인 전송은 이어지고 새 요청만 기다립니다. 다른 네트워크로 바뀐 것이 확인되면 공유를 멈춥니다.

Android가 전용 Wi-Fi를 닫으면 zRelay가 같은 이름과 암호로 **저장된 Wi-Fi**를 다시 열 수 있습니다. **잠금 상태에서 공유 유지**와 휴대폰의 Wi-Fi가 켜져 있고, 공유를 시작한 뒤 바꾼 설정이 없고, 데이터 한도와 자동 종료를 쓰지 않을 때만 됩니다. 1초, 3초, 8초 뒤에 최대 세 번 시도하고, 1분 이상 유지되면 다시 세 번 시도할 수 있습니다. Android가 앱을 종료해도 휴대폰을 재부팅하기 전까지는 같은 조건에서 복구합니다. 복구한 뒤에는 기기를 다시 승인하세요. 기억한 Mac은 스스로 승인을 요청할 수 있습니다. 끊긴 다운로드는 다시 시작해야 할 수 있습니다. **공유 종료**를 누르면 복구도 취소됩니다.

**설정 → 연결 기록**에서 최근 10건의 시각과 화면, 전원 상태를 확인하고 복사하거나 삭제할 수 있습니다. 암호, Wi-Fi 이름, 노트북 주소, 방문 기록은 저장하지 않습니다. 절전 옵션이 켜져 있다는 사실만으로 원인을 단정할 수 없습니다.

- **설정 → 속도와 배터리 → 잠금 상태에서 공유 유지**는 처음부터 켜져 있고 배터리를 더 씁니다. 바로 아래의 **절전 예외**와 함께 쓰세요. 공유를 시작할 때 zRelay가 허용할지 묻고, 꺼져 있으면 첫 화면에 표시합니다. 그래도 Android가 백그라운드 통신을 제한할 수 있습니다.
- 앱을 삭제하면 Android가 절전 예외를 지웁니다. 공유 중에 바뀌면 **설정 → 연결 기록**에 남습니다. 갤럭시의 **절전 예외 앱** 목록에는 zRelay가 나오지 않습니다. 배터리 사용이 이미 **제한 없음**이라 추가할 필요가 없습니다.
- 최근 앱에서 닫아도 공유는 계속됩니다. 앱이나 알림의 **공유 종료**를 누르면 끝납니다.
- **설정 → 연결할 수 있는 기기 → 승인 자동 만료**를 비워 두면 공유 중 승인이 유지됩니다. IP가 다른 기기에 다시 배정될 수 있으니 쓰지 않는 주소는 차단하세요. **설정 → 한도**의 **공유 자동 종료**와 **데이터 한도**는 별개입니다. 데이터 한도는 모든 기기의 송수신량을 더하며 통신사 집계와 다를 수 있습니다.
- **설정 → 고급 → 동시 연결 수**는 모든 기기가 함께 쓰는 한도입니다. 낮추지 않으면 32,768개이고 휴대폰에 따라 더 적을 수 있습니다. 한도에 도달해도 Connect를 켜 두세요. DNS와 새 연결을 위한 여유를 남겨 두므로 시간이 초과된 요청만 다시 시도하면 됩니다. [연결 수와 메모리](PERFORMANCE.md#capacity-and-memory)
- 브라우저 모드에서는 휴대폰의 마지막 확인된 응답 뒤 최대 90초, `-system`에서는 약 12초를 기다립니다. 어댑터나 IP가 바뀌면 더 일찍 끝날 수 있습니다.

**연결을 끊기 전에 저장하세요.** 수동 실행 중 `q`와 Enter로 종료합니다. 브라우저 모드에서는 종료하거나 연결이 끊기면 전용 창이 닫히고 임시 프로필이 삭제됩니다.

### 승인했는데 사이트가 안 열릴 때

**승인**은 휴대폰이 노트북에 사용을 허락했다는 뜻입니다. 데이터가 오가는지 보려면 프록시를 설정한 브라우저에서 새 HTTPS 사이트를 여세요. 그다음 휴대폰에서 그 기기를 누르고 **연결 기록**을 여세요. 노트북 안내 페이지에는 실패한 뒤에 같은 기록이 나옵니다. example.com을 열면 외부로 연결해 모바일 데이터를 쓸 수 있습니다.

- **요청**이 그대로면 캐시나 기존 터널을 쓰고 있을 수 있습니다. 다른 사이트를 여세요. 브라우저 모드라면 전용 창을 쓰세요. 모든 앱이라면 Connect가 켜져 있는지 확인하세요.
- **DNS**나 **허용 주소 없음**이 늘면 휴대폰의 연결망과 휴대폰에 켜 둔 VPN을 확인하세요.
- **TCP 연결 실패**가 늘면 휴대폰 브라우저로 같은 사이트를 열어 보세요.
- **응답**은 TLS 협상 메시지만 받아도 늘어납니다. 실제 페이지도 확인하세요.

같은 IP의 다른 앱과 탭도 합산되며 방문 주소는 저장하지 않습니다. 기기를 차단하거나 공유를 종료하면 숫자가 초기화됩니다. 승인된 노트북에서는 안내 주소의 `/diagnostics`로 같은 정보를 볼 수 있습니다. 조회해도 승인 기간은 늘어나지 않습니다.

### 화면 잠금 진단

휴대폰을 등록하고 **프록시 자동 검색**을 켠 뒤 휴대폰의 Wi-Fi에 연결하세요. Connect 폴더에서 별도 터미널을 열어 아래 중 **한 가지**를 실행하세요. 브라우저나 프록시 설정은 바뀌지 않습니다. 인터넷 확인은 HTTPS를 켜고 노트북을 승인한 뒤에 사용하세요. **모바일 데이터 요금이 발생할 수 있습니다.**

| 진단 | macOS 또는 Linux | Windows PowerShell |
|---|---|---|
| 로컬 연결만 확인 | `./zRelay-Connect -check 2m -lang ko` | `.\zRelay-Connect.exe -check 2m -lang ko` |
| 로컬 연결과 웹 확인 | `./zRelay-Connect -check 30m -check-web https://example.com/ -lang ko` | `.\zRelay-Connect.exe -check 30m -check-web https://example.com/ -lang ko` |
| 속도 한 번 측정 | `./zRelay-Connect -check 2m -check-url https://example.com/file.bin -lang ko` | `.\zRelay-Connect.exe -check 2m -check-url https://example.com/file.bin -lang ko` |

- **로컬 연결.** 안내에 따라 휴대폰을 잠그세요. 지정한 시간(`5s`~`60m`) 동안 3초마다 휴대폰의 서명된 UDP·HTTP 응답을 확인합니다. 로컬 응답만으로 인터넷 연결을 판단할 수 없습니다.
- **웹 확인.** 30분 검사에서는 **시작·2분·30분**에 프록시를 통해 HTTPS HEAD 요청을 한 번씩 보냅니다. 첫 결과를 기준으로 잠금 후와 비교하세요. 2분 이하로 지정하면 시작과 종료 때만 검사합니다. 매번 같은 휴대폰과 공유 세션, Wi-Fi 연결을 확인하며 페이지 본문을 요청하지 않습니다. 마지막 검사는 최대 15초 더 걸릴 수 있습니다.
- **결과 해석.** 건너뛴 검사는 로컬 확인에 실패한 경우입니다. `CONNECT 403`이면 승인·HTTPS 설정·한도를 확인하고, `CONNECT 502`이면 [연결 단계별 수치](#승인했는데-사이트가-안-열릴-때)를 보세요. `CONNECT 200` 뒤에는 TLS와 사이트의 HTTP 코드를 확인하세요. `HTTP 405`도 서버가 응답했음을 뜻하며 HEAD를 거부한 경우일 수 있습니다. 검사 사이에 끊김이 없었다는 보장은 없습니다.
- **속도 측정.** 예시 파일 주소를 실제 공개 HTTPS 파일 주소로 바꾸고 **실행 전에 휴대폰을 잠그세요.** 한 번만 다운로드하며 본문 최대 8 MiB와 추가 통신량이 발생합니다. `-check-url`과 `-check-web`은 하나만 쓰세요. 둘 다 계정 정보·포트·쿼리·프래그먼트가 없는 공개 HTTPS 주소를 사용하며 리디렉션을 따르지 않습니다.

### 직접 연결하거나 설정 복구하기

- 자동 탐색이 안 되면 `-host` 뒤에 휴대폰의 사설 IPv4 주소를 넣어 실행하세요. 등록한 휴대폰인지 서명으로 확인합니다.
- `-system`은 확인을 받은 뒤 macOS Wi-Fi 또는 Windows 사용자 프록시를 설정합니다. 기존 설정과 충돌하면 적용하지 않습니다. 비정상 종료 후에는 다른 Connect를 종료하고 `-restore`로 복구한 뒤 설정을 확인하세요.
- [PAC 또는 수동 연결](#첫-연결)은 휴대폰에 표시된 주소를 사용하세요. 공유를 마치면 노트북의 프록시 설정을 원래대로 복원하세요.
