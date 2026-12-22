# Connect a laptop to zRelay

[한국어 안내](#한국어) · [First connection](#first-connection) · [Mac approval](#approve-mac) · [Mac troubleshooting](#mac-help) · [Mac menu bar](#mac-status) · [All apps](#all-apps) · [Automatic setup on Mac](#mac-wi-fi) · [Ping and Tailscale](#ping-and-tailscale) · [Optional browser setup](#optional-browser-setup) · [Browser startup at login](#start-at-login) · [Screen lock test](#test-with-the-screen-locked)

For a Mac, use the menu bar and approve the Mac on the sharing phone. On Windows, Linux or the command line, pair once using the phone code. For All apps, compare the Connect code and laptop IP, then tap **Allow once**. For [another phone without installing an app](PROXY-SETUP.md#another-phone), scan the guest QR in zRelay and set the web proxy on that Wi-Fi.

## First connection

1. Use an Android 11+ phone with mobile data. Turn Wi-Fi on and the system hotspot off. **All apps** starts on after installation or a settings reset. An update keeps your saved choice. If you turned it off, turn it back on for laptop apps. For web only, see [browser setup](#optional-browser-setup) or [PAC](#web-proxy).
2. Tap **Start Wi-Fi**. Read the notice and tap **Agree and start** when prompted. On Android 11–12, turn on Location services and allow precise location for Wi-Fi setup. On Android 13+, allow Nearby devices.
3. If Android opens Wi-Fi settings, disconnect from the current network. Leave Wi-Fi on without joining another network. Return to zRelay and setup resumes after it checks the connection. If the phone rejoined a network or the request expired, disconnect from that network and tap **Start Wi-Fi** again.
4. Wait for **Private Wi-Fi is ready**. Choose the [Mac menu](#approve-mac) or [manual pairing](#manual-pairing). Stay on this Wi-Fi if the laptop says “No internet.” Restore any proxy or PAC settings you changed for zRelay before starting All apps.

If you need the app offline, tap **Show** for the Wi-Fi password, join from the laptop and [download and verify Connect from the phone](PROXY-SETUP.md#download-connect-from-the-phone). For the download, match the laptop IP and tap **Allow web**. Skip the page if the app is installed.

<a id="approve-mac"></a>

### Approve a Mac from the menu bar

Use matching zRelay apps on the Mac and phone. This menu requires **All apps** and a phone that supports signed Mac approval. Update zRelay on both devices if prompted.

1. Open `zRelay.app`. It starts looking for your phone. Select **Connect** if disconnected. If the Mac already joined the private Wi-Fi, go to step 3.
2. Tap **Mac · Show Wi-Fi QR** on the phone. In the Mac menu, choose **Scan Wi-Fi QR code…**, allow Camera and scan the phone screen. Verify the Wi-Fi name and click **Join**. This can switch your current network. Allow Location Services when prompted. zRelay uses that permission to check the Wi-Fi name (SSID) and requests no coordinates. The QR includes the Wi-Fi password, so keep it private. You do not need to type it.
3. Close the QR dialog. Under **Approve on your phone** in the Mac menu, read the Mac device code and its Wi-Fi IPv4 address. Compare both with **Mac pending** on the phone. Tap **Allow once** only when both match. If either differs, tap **Block**. A browser IP approval alone cannot authorize the Mac menu.
4. Connect verifies the phone’s signed approval for this Mac key, IP and session. Only then approve the temporary routes and DNS in the macOS administrator prompt. Enter an administrator password only in that system prompt. Wait for **Connected · All apps** and open a new HTTPS site.
5. Keep Connect running. Select **Disconnect** to restore network settings, then tap **Stop sharing** on the phone. For later sessions, [remember the Mac](#mac-wi-fi) only if you trust it.

**Optional phone check.** Once the Mac has joined Wi-Fi, tap **Show six-digit code** on the phone. Keep the dialog open, choose **Use six-digit code…** on the Mac, enter all six digits and click **Confirm**. The code changes every 30 seconds. The phone accepts the current and immediately previous code while the dialog is active, for up to 3 minutes. A successful check consumes the code. Closing the dialog ends the check. After 5 requests in a minute, wait a minute and show a new code. This only checks the phone. Still compare the Mac device code and IP and approve on the phone.

<a id="mac-help"></a>

### If the Mac cannot connect

Select **Show details…** for the error. After correcting the cause, choose **Retry connection**. If disconnected, select **Connect**.

| What you see | What to check |
|---|---|
| No camera or scan permission | In System Settings → Privacy & Security, allow Camera. For Wi-Fi name verification, allow zRelay under Location Services. Without scanning, join in macOS Wi-Fi settings using the name and password under **Show** on the phone. |
| QR mismatch or changed phone identity | Stop and check the sharing phone. Scan its current protected Wi-Fi QR again. Approve a replacement phone only after verifying the new request on both screens. |
| Phone not found | Check the Mac joined the phone’s Wi-Fi and has an IPv4 address. Allow Local Network access if prompted. Restart sharing with **All apps** on if discovery failed. |
| Update requested or approval could not be verified | Update the phone app to match the Mac. Check that the phone is the Wi-Fi gateway and that the Mac code and IP match. A saved phone or a six-digit code alone cannot start a tunnel. |
| Blocked or approval timed out | Approval waits up to 2 minutes. For a blocked device, tap **Unblock** on the phone first. Retry on the Mac, then compare the fresh request and approve. |
| No administrator prompt or connection lost | Check the phone’s session and data limit. For a canceled prompt, retry and authorize the requested change. If Wi-Fi dropped, rejoin it and check for a new approval. Run only one copy of Connect. |

<a id="manual-pairing"></a>

### Windows, Linux and terminal pairing

Use **Show** on the phone to join its Wi-Fi with the displayed password. Choose **Connect** in the [desktop app](#desktop-apps) or run [terminal Connect](#manual-connection). On first pairing, enter the 12 characters under **Phone code · Terminal, Windows and Linux**. This identifies the phone. The six-digit option is for the Mac menu only.

For All apps, compare the temporary Connect device code and the laptop’s Wi-Fi IPv4 address on both screens. Tap **Allow once** on the phone only if both match, then allow the laptop’s network changes. Connect creates a new key each time it starts. The phone cannot remember it. If an old approval remains on that IP, choose **Block → Unblock** for that IP before retrying. [Mac automatic setup](#mac-wi-fi) uses a separate Mac key.

## Desktop apps

Extract the entire ZIP. Run one copy of Connect at a time. Quit a terminal session with `q` and Enter or disable Mac automatic setup before connecting in the app.

| Platform | Open | Controls |
|---|---|---|
| macOS 12+ | `zRelay.app` | Use [Mac menu approval](#approve-mac). Homebrew Tailscale needs no extra setting. |
| Windows | `zRelay.exe` | Select **Connect**. See [Windows app](#windows-app). Keep the Wintun DLL in the same folder. |
| Linux | `zrelay` | Use a graphical session with GTK 3.24+ and select **Connect**. Keep the helper, desktop file and icon together. |

Run these Homebrew commands before switching Wi-Fi. Homebrew downloads the ZIP for your system from GitHub Releases and verifies its SHA-256 checksum. No GitHub sign-in is required. On Windows, run the commands in WSL 2 with Windows executable interoperability enabled or download the Windows ZIP directly.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

If Homebrew reports `No available formula` or suggests `zwallet`, run `brew update` and retry the install. If the error persists, check the registered tap with `brew tap-info 2lab-ai/tap`.

<a id="windows-app"></a>

### Windows app

The window shows the state, the next step and the path from **This laptop** to **Phone** and **Internet**. While All apps is connected it shows the current speed, the phone’s response time and the number of open connections. A dash means that there is no recent value. **Internet** changes to **In use** when open connections carry data. The app does not contact a test site.

Tap **Allow once** on the phone, then allow `zRelay-Connect` in the Windows prompt. The permission also covers reconnecting to this phone until you choose **Disconnect** or quit. If the prompt does not appear, look for a flashing shield on the taskbar.

**A lost connection comes back by itself,** without another prompt. The window says **Reconnecting…** with the reason and the time since the loss. If it takes longer, **Retry now** shortens the wait. If the phone started a new sharing session, approve this laptop there again. Windows asks again only after you pair another phone, or when you choose **Retry** after a refused prompt or a problem on this laptop.

Closing or minimizing the window keeps the connection. The icon in the notification area shows the state. Click it to open the window, or right-click it to connect, disconnect or quit. **Quit zRelay** ends the connection and restores the network settings.

| Window | What to do |
|---|---|
| **Approve on your phone** | Tap **Allow once** only if the Connect code and the laptop IP match on both screens. |
| **Phone not found** | Turn on sharing and join the phone’s Wi-Fi on the laptop. If you changed phones, choose **Pair another phone**. |
| **Reconnecting…** or **Trying again…** | Nothing at first. If it lasts, check that the phone is near and still sharing. |
| **Network routes not set** or **DNS not set** | Turn off other VPNs. The laptop keeps trying. **Retry now** shortens the wait. |
| **Network adapter did not start** | Keep all files of the ZIP in one folder and turn off other VPNs. |
| **Phone data limit reached** or **Phone cannot approve now** | Raise the data limit, or start sharing again with **All apps** on. The laptop notices the change by itself. |
| **Approval not confirmed** | An earlier approval can remain on this IP. Choose **Block → Unblock** for this laptop on the phone and allow the new request. |
| **Blocked on the phone** | Tap **Unblock** for this laptop in zRelay on the phone, then **Retry**. |
| **Windows permission needed** or **Laptop setup did not finish** | Choose **Retry** and allow `zRelay-Connect` when Windows asks. |
| **Network settings not confirmed** | Choose **Retry**. If the laptop is offline without zRelay, restart Windows. |

The CLI is available as `zrelay-connect`. The Mac Wi-Fi setup scripts are in the ZIP.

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

**Read the panel.** The top line answers whether the connection works. The largest number is the current round trip, next to the recent replies. Below it, one line runs from this Mac through **Phone**, **Internet** and **Tailscale**. Each hop shows its state, latest value and age. A red × on the line marks where the connection breaks. Rates beside **This Mac** cover zRelay traffic only.

**If the link drops,** zRelay reconnects by itself as soon as the phone is back. The same phone needs no click and no password until you choose **Disconnect** or quit. If the phone started a new sharing session, approve this Mac there again. zRelay stops and shows the reason if the phone declines this Mac or you cancel the macOS prompt.

**Retry without a password.** While the tunnel is up, **Retry connection** builds it again and keeps the administrator’s approval. It moves to the top of the menu if the phone, the Internet, Tailscale or the selected device does not reply or is slow. **Disconnect** gives the approval back, so the next **Connect** asks for the password.

**Check a device.** With Homebrew Tailscale running, choose **Choose a Tailscale device…**, select a name or enter its IPv4 address in `100.64.0.0/10`, then click **Start ping**. The app checks ICMP about every 5 seconds, waiting for the previous check to finish. A separate probe after a reply reports a direct path or **DERP** with a relay region when available. The path can change between probes. A peer reply alone cannot confirm Internet access or which connection carried it. **Stop peer ping** and **Quit zRelay** clear the selection and history. Disconnecting the relay alone leaves the checks running.

**Check Internet access.** Click **Check** beside **Internet** or choose **Refresh network and ping**. zRelay contacts Google and Cloudflare with HTTPS HEAD requests. **Automatic HTTPS checks** are off at launch. Enable them to repeat the requests every 30 seconds. Both sites must return HTTP 204 for a check mark. One success is shown as **Partly working**. A redirect may indicate sign-in. These checks may use mobile data. [Privacy policy](../PRIVACY.md)

**Open Network details…** for the last ten attempts with timestamps, average, minimum and maximum, timeouts, interfaces, routing, TCP and UDP connections, traffic totals and both HTTPS results. The average covers replies only. A timeout is an open column with a cross and an attempt without a result is a dot. Results disappear when they get old: phone 9 seconds, Tailscale 25, selected device 35, Internet 45. Opening `zRelay.app` again from Finder or Spotlight also opens this window.

**Compare the hops.** If the phone replies quickly but the selected device is slow, check its path and compare another device. If both slow down, check the local Wi-Fi and compare phone response times with the screen on and locked.

**Tailscale** uses the phone while zRelay holds the temporary IPv4 default route. zRelay requests that route for every connection and reads Tailscale’s status without changing it. If another connection such as Ethernet keeps the default, the Tailscale hop says **May not use the phone**. **Check Tailscale control path…** appears while the route is active.

**On a Mac with a camera housing,** macOS can run out of room for the item. If macOS reports the item hidden, zRelay drops the number and keeps the symbol. If the symbol is hidden too, a small capsule appears directly below the housing. Turn it off with **Show below the camera if hidden**. If you see neither, open `zRelay.app` again for the details window. Its **Menu** button has every control.

## All apps

Restore any proxy or PAC settings you changed for zRelay. This mode needs no proxy configuration. If **All apps** is off, stop sharing, turn it on and restart sharing. This enables **Auto proxy discovery** and **TCP, UDP and ping** together. Turning the home switch off restores your previous selection. Review the sharing notice when the scope changes.

<a id="mac-wi-fi"></a>

### Automatic setup on Mac

**For login startup**, disconnect the menu bar app and get the Mac ZIP from the phone’s local setup page. Connect starts the macOS administrator prompt when you join the paired phone’s Wi-Fi. This works independently of captive portal detection and the Mac’s Auto proxy discovery switch.

1. **Keep Connect in place.** Join the phone’s private Wi-Fi and extract the verified Mac ZIP to a permanent local folder such as `~/Applications`. Keep the files together. If you enabled [browser startup at login](#start-at-login), save your work and run `./zRelay-Connect -autostart disable` in the Connect folder first.
2. **Pair the phone.** Open `zRelay.command` and choose **Set up automatically**. On first pairing, enter the 12-character **Phone code · Terminal, Windows and Linux** from the phone.
3. **Register the Mac.** On the phone, tap **Remember this Mac** beside its IP. Compare the IP and the separate Mac device code (for example, `AAAA-BBBB-CCCC`) on the two screens. Tap **Remember and allow** only if both match. **Allow once** grants access for the current session only.
4. **Authorize the connection.** When you expect a connection, approve the macOS system prompt with Touch ID if offered or an administrator password. Enter that password only in the system prompt. Connect never receives or stores it.

**Next time**, start Wi-Fi with **All apps** on and join it from the Mac. For automatic Wi-Fi joining, use [saved Wi-Fi](#saved-wifi) and enable Auto-Join on the Mac. A per-user LaunchAgent starts watching at setup and at Mac login. Connect checks the paired phone’s signature and the phone verifies the registered Mac’s signature before granting its IP access. Approve the system prompt each time. If the phone’s idle timeout expires, approve the IP again for that session.

**To retry or stop**, reopen `zRelay.command` and choose **Reconnect**, **Disable** or **Cancel**. Disabling automatic setup on the Mac leaves the phone’s registration intact. On the phone, use **Remembered Macs → Forget** to remove it and end the current connection. **Block** on an identified Mac also removes its registration and ends access.

**If Internet does not start after approval**, check that the phone is in **All apps** mode. Browser-only sharing cannot route arbitrary Mac apps. If the administrator prompt does not appear, check the phone’s sharing mode, the Mac’s Wi-Fi and the registration. Check Local Network access and Login Items in System Settings. Save your work and try **Reconnect**. The Mac download lacks Apple notarization. If macOS blocks it, keep security protections on and use [PAC for web access](#web-proxy).

### Manual connection

If automatic setup is active on the Mac, reopen `zRelay.command` and choose **Disable** first.

| Laptop | How to start after extracting the ZIP | Requirements |
|---|---|---|
| macOS | Choose **Just once** in `zRelay.command` or run `./zRelay-Connect` | Approve the system prompt |
| Windows | Run `.\zRelay-Connect.exe` in PowerShell | Windows 10 version 2004 or later. Keep the bundled Wintun files together and approve UAC. |
| Linux | Run `./zRelay-Connect` | Enable IPv6. Have `pkexec`, `iproute2`, `resolvectl` and the local systemd-resolved DNS stub available. |

1. Start Connect as shown above. On first pairing, enter the [12-character phone code](#manual-pairing). Connect verifies the phone’s signed replies.
2. Check the temporary Connect code and laptop Wi-Fi IP against the request on the phone, then tap **Allow once**. Allow administrator access on the laptop each time. Wait for **All apps connected** and leave Connect running.
3. Open a website or try your usual SSH client. If setup fails, check the prerequisites and conflicting VPN routes, then press `r` and Enter to retry.
4. Press `q` and Enter to exit. Wait for Connect to remove its temporary routes and DNS settings, then tap **Stop sharing**. To revoke one laptop’s access, tap **Block** next to its IP.

### Ping and Tailscale

Use these checks after either automatic or manual setup. To isolate the phone’s connection, disconnect other internet links on the laptop and check its traffic counters on the phone.

1. Run `curl -I https://example.org` to check DNS and HTTPS. Use `curl.exe` in Windows PowerShell. Run `ping 1.1.1.1` to test public ICMP Echo. Some networks block Echo.
2. For Tailscale, leave the exit node off to avoid competing default routes. Connect All apps first, then start Tailscale. With the Tailscale CLI, find an online device in `tailscale status`. Replace `PEER` below with its Tailscale IP.
3. Run `tailscale ping --until-direct=false --c=3 PEER` to check for a direct or relayed path. Try `tailscale ping --tsmp --c=2 PEER` to test WireGuard, then `ping PEER` to check OS-level Echo. The peer’s firewall or tailnet policy can block the last test. [Tailscale diagnostics](https://tailscale.com/docs/reference/troubleshooting/network-configuration/tcp-connection-two-devices)

**Mac with Homebrew Tailscale.** If web requests work but Tailscale cannot reach the control server, quit manual Connect with `q` and Enter. Keep the phone in All apps mode. In the extracted folder, open `zRelay-Tailscale.command` or run `./zRelay-Connect -mac-primary` and approve the temporary IPv4 default. This option requires the paired phone to be the current Wi-Fi gateway. It keeps the local phone route on Wi-Fi and releases its temporary gateway when Connect stops. It does not sign in, restart Tailscale or switch accounts. Run `Check.command` while connected. `SystemDial connected=true` confirms a TCP connection to the control server. Login and peer connectivity are separate checks. If Tailscale needs login, inspect `tailscale switch --list` before starting a new login. To return to standard All apps, quit and start Connect without this option.

A successful peer ping alone does not identify the upstream network. On macOS the Tailscale app may [bind traffic to a specific interface](https://github.com/tailscale/tailscale/issues/21198). Tailscale over zRelay on a physical Mac is unverified.

### Traffic scope

Connect uses a virtual interface (TUN) for public outbound IPv4 and IPv6 (`2000::/3`) TCP and UDP ports 1–65535, including 80 and 443, and ICMP Echo. It configures Cloudflare DNS (`1.1.1.1` and `1.0.0.1`). Apps with their own DNS settings and more specific routes can take a different path. This mode adds no VPN encryption. Use encrypted applications.

When both sides support it, **All apps** can reuse one phone UDP socket for traffic from the same laptop source port and IP family to multiple public destinations. The phone accepts replies only from the addresses and ports contacted. **UDP (shared)** in Mac network details indicates that this option is active on the transport. Other connections can use separate sockets. A carrier may rewrite the public port or block UDP, so a direct Tailscale path is never guaranteed.

The laptop’s ping payload stays local. Connect returns a reply only after the phone receives a matching Echo response. Raw IP forwarding, traceroute and inbound port opening are unsupported. [How it works](HOW-IT-WORKS.md#all-apps)

## Web proxy

Record the original proxy settings. Copy the URL ending in `/proxy.pac` from the setup page and paste it into the field below. Alternatively, enter the displayed phone IP and port manually for HTTP and HTTPS. Use one method at a time. Match the laptop IP on the phone and tap **Allow web**.

| System | Where to paste the PAC URL |
|---|---|
| macOS | System Settings → Network → Wi-Fi → Details → Proxies → Automatic proxy configuration |
| Windows | Settings → Network & internet → Proxy → Use setup script |
| Linux (GNOME) | Network → Network proxy → Automatic |

Open a fresh HTTPS site to check the connection. On fresh setup, the web proxy forwards HTTPS on port 443 and HTTP on port 80. Saved choices are retained. Plain HTTP can expose request and response contents. To disable it for web guests, turn off HTTP under **Settings → Proxy**, save and restart sharing. The local setup page still works. Web-only approval never grants other ports, UDP or ping.

**When you finish**, tap **Stop sharing** on the phone and restore the laptop’s original proxy settings. To disconnect one laptop, tap **Block** next to its IP. An IP can be reassigned, so block unused addresses.

## Port forwarding

1. Turn off **Settings → Automatic setup → Auto proxy discovery** and turn on **Proxy → TCP, UDP and ping**. Save and restart sharing. Join the private Wi-Fi and open the laptop setup address.
2. Before downloading, match the pending laptop IP on the phone and choose **Manual laptop access… → Allow all ports**. This authorizes all public TCP and UDP ports and ping for that IP. If you already tapped **Allow web**, block and unblock that IP, then reload the setup page. Download and verify the ZIP if needed. These commands skip pairing.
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

1. **Enable discovery.** Turn off **Settings → Proxy → TCP, UDP and ping** for this browser-only mode. In **Settings → Automatic setup**, turn on **Auto proxy discovery** and **Open the setup page**, then save. Restart sharing if it’s already running. With discovery on, devices on this Wi-Fi can request the installation’s public key before approval.
2. **Download from the phone.** Join the phone’s Wi-Fi, open its full local `http://` address and tap **Allow web** for the matching laptop IP. Under **Download zRelay Connect**, confirm your OS and [choose the right processor](PROXY-SETUP.md#download-connect-from-the-phone). The phone serves the ZIP directly, even without internet. The local HTTP download is unencrypted. Check its SHA-256 using **Verify Connect download** on the phone or compare it with the [matching release](https://github.com/2lab-ai/zrelay/releases) through a trusted channel before running it.
3. **Run Connect.** Extract the ZIP to a permanent folder, open a terminal there and run the command below. Desktop builds lack Apple notarization and a Windows publisher signature. If blocked, leave security protections on and use PAC.
4. **Pair in the terminal.** Enter the phone’s 12-character code on first pairing. Connect verifies the phone’s signed replies. If prompted, match the laptop IP and tap **Allow web**. Keep using the terminal for this separate browser.

| macOS or Linux terminal | Windows PowerShell |
|---|---|
| `./zRelay-Connect` | `.\zRelay-Connect.exe` |

**If the setup page stays closed**, check both switches and restart sharing after changing them. In Connect, press `r` then Enter to retry. If the window is open, type the phone’s address there. On Linux, check that Chrome, Chromium or Edge is available under `/usr/bin`.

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

Under **Settings → Private Wi-Fi**, leave **Use temporary Android hotspot** off to reuse the same Wi-Fi Direct credentials. The phone encrypts the saved password. Leave the password field blank to keep it. To rotate it, choose **New password → Generate → Save** and reconnect next session.

A custom Wi-Fi name takes 1–32 printable ASCII characters and a password takes 8–63. If the name lacks `DIRECT-` followed by two letters or digits, zRelay adds `DIRECT-zR-` and may shorten it to 32 characters. Use the displayed name.

If Wi-Fi Direct is unavailable, enable the temporary hotspot and restart sharing. Android assigns a fresh name and password each time. Switching it off restores your saved network.

## Screen lock and recovery

During startup zRelay waits up to 45 seconds for Wi-Fi Direct. If the framework reports an inactive group with no clients, the app checks for the same owner, saved name and password and two inactive interface readings before asking Android to create the group again. A busy radio can still decline.

Android can return an empty Wi-Fi Direct report when the phone locks. zRelay keeps sharing as long as the same kernel interface, private address, subnet and listener are active and there is no contradictory ownership report. A brief lookup failure pauses new requests and approvals while existing transfers continue. An idle group with no clients is valid. A confirmed change of network identity stops sharing.

If Android drops the group or its control channel, the running service can reopen **saved Wi-Fi** with the same name and password. Enable **Keep sharing when locked**. Automatic recovery requires unchanged settings, phone Wi-Fi on, no session data budget and no stop timer. There are up to three retries with 1, 3 and 8 second delays. Allow another set after a minute of stable sharing. If the group is rebuilt, reconnect the laptop if necessary and check the matching code and IP for All apps or approve the IP for web access if requested. A remembered Mac can request approval automatically. Active downloads may need restarting. Stop cancels pending recovery.

**Settings → Screen lock → Connection history** keeps the last ten events on this phone with the screen and power state. Copy or clear them there. No passwords, Wi-Fi names, laptop addresses or browsing history are recorded. A power setting by itself cannot establish the cause. [Android Low Power Standby](https://developer.android.com/reference/android/os/PowerManager#isLowPowerStandbyEnabled()) can restrict the network of a running foreground service.

- **Settings → Screen lock → Keep sharing when locked** is on by default and uses extra battery. If traffic stops, open **Battery settings** and allow unrestricted use for zRelay if available. Android may still limit background activity.
- Android clears per-app battery exemptions when an app is uninstalled. After reinstalling, open zRelay **Settings → Screen lock → Allow battery exemption** and approve the system prompt. On Galaxy, add zRelay to **Never sleeping apps** separately.
- Closing the app from Recents keeps sharing active. If Android terminates it, recovery on the same boot requires saved Wi-Fi, unchanged settings, screen-off sharing enabled, no data limit and no stop timer. After recovery, approve any pending devices again. **Stop sharing** in the app or notification ends the session.
- Under **Devices and timers**, set **Idle timeout** to 0 to keep approvals for the session. Revoke unused addresses because IPs can be reassigned. Check the stop timer and data limit separately. The data limit counts relayed uploads and downloads across all devices. Your carrier’s figures may differ.
- **Proxy → Concurrent TCP and UDP connections** sets the limit shared by all devices. The default is 32,768 (range 16–32,768). Set a lower value here to restrict the number of connections. Idle TCP tunnels close after 180 seconds independently of approval.
- In **All apps**, Connect can carry many streams over up to four Wi-Fi connections to the phone. A phone without multiplexing support uses individual tunnels. Direct connections are limited to 192 or the configured limit, whichever is lower. Each destination still counts toward the connection limit even when UDP sockets are shared. Available memory, open file limits, the carrier and destination servers can reduce capacity. The 30,000-connection test used loopback on a host. That count is unverified on physical Android devices.
- Connect keeps room for DNS and new TCP connections and releases idle UDP tunnels under load. If the phone is full, leave Connect running. As other transfers finish, retry any timed-out request in its app without choosing **Reconnect**.
- Connect tries signed HTTP checks after six seconds without UDP replies. On an unchanged link it waits up to 90 seconds after the last verified reply in browser mode or about 12 seconds in system mode. Losing the adapter or address can end the session sooner.

**Save before disconnecting.** Press `q` then Enter to quit a manual session. In browser mode, exiting or disconnecting closes the dedicated window and removes its temporary profile.

## Web traffic

**Approved** means the phone granted access. Open a fresh HTTPS site in the browser using the proxy, then return to **This laptop’s web traffic**. You can also check the IP’s counters on the phone. **Open example.com** makes an external request and may use mobile data.

| What changed | What to check |
|---|---|
| Requests stayed flat | Try a new site to avoid the cache or a reused tunnel. Check the PAC or manual settings. In browser mode, switch to the dedicated window. For All apps, check that Connect is still running and the administrator prompt was accepted. |
| DNS or Address | Lookup failed or no permitted public address remained. Check the active phone network, including VPN. |
| TCP fail | The phone could not connect. Try the same site in the phone browser. |
| No reply | The connection closed before any bytes came back. |
| Reply increased | Some bytes came back, possibly only a TLS message. Check the page itself. |

Counters include other apps and tabs on that IP and omit destination names. Revocation or stopping sharing clears them. Approved laptops can read `/diagnostics` at the local setup address. Polling does not renew approval.

## Test with the screen locked

Pair once, join the phone’s Wi-Fi and leave automatic setup on. Run **one** command in a second terminal in the Connect folder. The test leaves your browser and proxy settings alone. For internet checks, enable HTTPS and approve the laptop before locking the phone. **Mobile data charges may apply.**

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

- For Korean, choose **Settings → Language → 한국어 → Save** and use `-lang ko` on the laptop.
- If discovery fails, pass `-host` followed by the phone’s displayed private IPv4 address. Connect still checks the signature.
- `-system` asks before changing the macOS Wi-Fi proxy or Windows user proxy. Conflicting settings prevent activation. After a crash, exit other copies, run `-restore` and check the settings.
- For [PAC or manual setup](#first-connection), use the phone’s displayed address. Restore the laptop’s original proxy settings when you finish.

## 한국어

[첫 연결](#첫-연결) · [Mac 승인](#approve-mac-ko) · [Mac 연결 문제](#mac-help-ko) · [Mac 메뉴 막대](#mac-status-ko) · [모든 앱](#모든-앱) · [Mac 자동 설정](#mac-wi-fi-ko) · [ping과 Tailscale](#ping과-tailscale) · [전용 브라우저 자동 설정](#전용-브라우저-자동-설정) · [로그인 시 브라우저 자동 실행](#로그인할-때-자동-실행하기) · [화면 잠금 진단](#화면-잠금-진단)

Mac은 메뉴 막대에서 연결을 요청하고 공유하는 휴대폰에서 승인하세요. Windows·Linux와 터미널에서는 처음 등록할 때 휴대폰 코드를 입력합니다. 모든 앱 연결은 Connect 기기 코드와 노트북 IP를 대조하고 **한 번 승인**을 누르세요. [다른 휴대폰에서 앱 설치 없이](PROXY-SETUP.ko.md#another-phone-ko) 웹을 쓰려면 zRelay의 게스트 QR을 스캔하고 전용 Wi-Fi에 프록시를 설정하세요.

### 첫 연결

1. Android 11 이상 휴대폰에서 모바일 데이터와 Wi-Fi를 켜고 기본 핫스팟을 끄세요. 한국어로 바꾸려면 **Settings → Language → 한국어 → Save**를 선택하세요. 설치 직후나 설정 초기화 후에는 **모든 앱**이 켜져 있습니다. 업데이트해도 저장한 선택은 유지됩니다. 전에 껐다면 노트북 앱을 쓰기 위해 다시 켜세요. 웹만 쓰려면 [전용 브라우저](#전용-브라우저-자동-설정)나 [PAC](#웹-프록시)를 선택하세요.
2. **Wi-Fi 열기**를 누르고 안내가 나오면 읽은 뒤 **동의하고 시작**을 누르세요. Android 11·12에서는 위치 서비스를 켜고 정확한 위치 권한을 허용하세요. Android 13 이상에서는 주변 기기 권한을 허용하세요.
3. Android Wi-Fi 설정이 열리면 현재 네트워크 연결만 해제하세요. Wi-Fi는 켜 두고 다른 망에 연결하지 마세요. zRelay로 돌아오면 연결 상태를 확인한 뒤 공유를 이어서 시작합니다. 휴대폰이 다시 연결됐거나 요청 시간이 지났다면 해당 네트워크 연결을 해제하고 **Wi-Fi 열기**를 다시 누르세요.
4. **전용 Wi-Fi 연결 가능**이 뜨면 [Mac 메뉴](#approve-mac-ko) 또는 [수동 등록](#manual-pairing-ko)을 따라 하세요. ‘인터넷 없음’이 떠도 노트북의 Wi-Fi 연결을 유지하세요. 모든 앱을 사용하기 전에 zRelay용으로 바꾼 프록시나 PAC 설정을 원래대로 돌리세요.

인터넷에 접속하기 전에 앱을 받아야 한다면 휴대폰에서 **보기**를 눌러 암호를 확인하고 노트북을 연결하세요. [휴대폰에서 Connect를 받아 검증](PROXY-SETUP.ko.md#휴대폰에서-connect-받기)하려면 IP를 대조한 뒤 휴대폰에서 **웹 승인**을 누르세요. 이미 설치했다면 페이지를 열 필요 없습니다.

<a id="approve-mac-ko"></a>

#### Mac 메뉴 막대에서 연결하고 휴대폰에서 승인하기

Mac 메뉴로 연결하려면 **모든 앱**을 켜세요. 휴대폰 앱이 Mac 승인 결과에 전자 서명을 할 수 있어야 합니다. 업데이트 안내가 뜨면 Mac과 휴대폰의 zRelay를 함께 업데이트하세요.

1. Mac에서 `zRelay.app`을 열면 휴대폰을 찾기 시작합니다. 연결이 끊긴 상태라면 **연결**을 누르세요. 이미 전용 Wi-Fi에 연결했다면 3단계로 가세요.
2. 휴대폰에서 **Mac · Wi-Fi QR 보기**를 누르세요. Mac 메뉴에서 **Wi-Fi QR 코드 스캔…**을 고르고 카메라를 허용해 휴대폰 화면을 스캔하세요. Wi-Fi 이름을 확인하고 **연결**을 누르면 현재 네트워크가 바뀔 수 있습니다. 위치 서비스 요청을 허용하세요. zRelay는 이 권한으로 Wi-Fi 이름(SSID)만 확인하며 좌표를 요청하지 않습니다. QR에 암호가 들어 있어 직접 입력할 필요가 없습니다. 믿을 수 있는 기기에만 보여 주세요.
3. 휴대폰에서 QR 창을 닫으세요. Mac 메뉴의 **휴대전화 승인 대기 중** 아래에 나온 Mac 기기 코드와 Wi-Fi IPv4 주소를 휴대폰의 **Mac 승인 대기** 요청과 대조하세요. 둘 다 일치할 때만 **한 번 승인**을 누르세요. 하나라도 다르면 **차단**을 누르세요. 브라우저에서 파일을 받을 때 한 IP 승인만으로는 Mac 메뉴로 연결할 수 없습니다.
4. Connect가 이 Mac의 키와 IP, 현재 공유에 대한 휴대폰의 승인 서명을 확인합니다. 그다음 macOS 관리자 권한 창에서 임시 경로와 DNS 변경을 허용하세요. 관리자 암호는 시스템 권한 창에만 입력하세요. **연결됨 · 모든 앱**이 뜨면 새 HTTPS 사이트를 열어 보세요.
5. 사용하는 동안 Connect를 켜 두세요. 마칠 때는 **연결 해제**로 네트워크 설정을 복원하고 휴대폰에서 **공유 종료**를 누르세요. 신뢰하는 기기에 한해 [다음 공유에도 Mac을 기억](#mac-wi-fi-ko)하도록 설정할 수 있습니다.

**휴대폰을 한 번 더 확인하려면** Mac을 전용 Wi-Fi에 연결한 뒤 휴대폰에서 **6자리 코드 보기**를 누르세요. 창을 열어 둔 채 Mac의 **6자리 코드로 확인…**에서 숫자 6자리를 입력하고 **확인**을 누르세요. 코드는 30초마다 바뀝니다. 창이 열린 동안 최대 3분간 현재 코드와 바로 전 코드만 유효합니다. 확인에 성공하거나 창을 닫으면 코드가 만료됩니다. 1분에 5번까지 요청할 수 있습니다. 한도에 걸리면 1분 뒤 새 코드를 여세요. 코드는 휴대폰 확인용입니다. Mac 기기 코드와 IP를 대조한 뒤 휴대폰에서 따로 승인해야 합니다.

<a id="mac-help-ko"></a>

#### Mac 연결 문제 해결

**자세히 보기…**에서 오류 내용을 읽고 아래 항목을 확인한 뒤 **연결 다시 시도**를 누르세요. 연결이 끊긴 상태라면 **연결**을 누르세요.

| 증상 | 확인할 내용 |
|---|---|
| 카메라를 사용할 수 없거나 스캔 권한이 없음 | 시스템 설정 → 개인정보 보호 및 보안에서 카메라를 허용하세요. Wi-Fi 이름을 확인하려면 위치 서비스에서 zRelay를 허용하세요. 스캔 없이 연결하려면 휴대폰에서 **보기**로 암호를 확인하고 macOS Wi-Fi 설정에서 직접 연결하세요. |
| QR이 일치하지 않거나 휴대전화 식별자가 바뀜 | 연결을 멈추고 공유하는 휴대폰을 확인하세요. 그 휴대폰의 현재 Wi-Fi QR을 다시 스캔하세요. 휴대폰을 바꿨다면 양쪽 화면에서 새 요청을 대조한 후에만 승인하세요. |
| 휴대폰을 찾지 못함 | Mac이 전용 Wi-Fi에 연결돼 IPv4 주소를 받았는지 확인하세요. 요청이 뜨면 로컬 네트워크 접근을 허용하세요. 자동 검색이 실패하면 **모든 앱**을 켜고 공유를 다시 시작하세요. |
| 업데이트 요청이 뜨거나 승인을 확인하지 못함 | Mac과 맞는 휴대폰 앱으로 업데이트하세요. Wi-Fi 게이트웨이가 휴대폰인지 확인하고 Mac 기기 코드와 IP를 대조하세요. 휴대폰 등록이나 6자리 코드만으로는 터널이 열리지 않습니다. |
| 차단됐거나 승인 시간이 지남 | 승인 대기 시간은 최대 2분입니다. 차단했다면 먼저 휴대폰에서 **차단 해제**를 누르세요. Mac에서 다시 시도하고 새 요청을 대조한 뒤 승인하세요. |
| 관리자 권한 창이 뜨지 않거나 연결이 끊김 | 공유 상태와 데이터 한도를 확인하세요. 권한 창을 취소했다면 다시 시도하고 변경을 허용하세요. Wi-Fi가 끊겼다면 재접속하고 새 승인 요청을 확인하세요. Connect는 한 번에 하나만 실행하세요. |

<a id="manual-pairing-ko"></a>

#### Windows·Linux와 터미널에서 등록하기

휴대폰에서 **보기**로 암호를 확인하고 표시된 Wi-Fi에 연결하세요. [데스크톱 앱](#desktop-apps-ko)에서 **연결**을 누르거나 [터미널에서 Connect](#수동-연결)를 실행하세요. 처음 등록할 때 **휴대전화 코드 · 터미널, Windows 및 Linux**의 12자리를 입력해 휴대폰을 확인하세요. 6자리 코드는 Mac 메뉴 전용입니다.

모든 앱을 쓸 때는 양쪽 화면에서 임시 Connect 기기 코드와 노트북의 Wi-Fi IPv4 주소를 대조하세요. 둘 다 같으면 휴대폰에서 **한 번 승인**을 누르고 노트북에서 네트워크 변경을 허용하세요. Connect를 실행할 때마다 새 임시 키가 생성되며 휴대폰에 등록할 수 없습니다. 같은 IP에 이전 승인이 남아 있으면 휴대폰에서 해당 IP를 **차단 → 차단 해제**한 뒤 다시 시도하세요. [Mac 자동 설정](#mac-wi-fi-ko)은 별도의 Mac 키를 사용합니다.

<a id="desktop-apps-ko"></a>

### 데스크톱 앱

ZIP을 받았다면 폴더 전체의 압축을 푸세요. Connect는 한 번에 하나만 실행하세요. 터미널에서 실행 중이면 `q`와 Enter로 종료하고 Mac 자동 설정을 사용 중이면 먼저 해제하세요.

| 플랫폼 | 실행 파일 | 사용 방법 |
|---|---|---|
| macOS 12 이상 | `zRelay.app` | [Mac 메뉴 막대에서 연결하고 휴대폰에서 승인](#approve-mac-ko)하세요. Homebrew Tailscale을 위해 따로 켤 설정은 없습니다. |
| Windows | `zRelay.exe` | **연결**을 누르세요. [Windows 앱](#windows-app-ko)을 참고하세요. Wintun DLL을 같은 폴더에 두세요. |
| Linux | `zrelay` | GTK 3.24 이상이 있는 데스크톱에서 실행하세요. 연결 프로그램과 아이콘, 데스크톱 파일을 함께 두세요. |

Wi-Fi를 바꾸기 전에 아래 명령을 실행하세요. Homebrew가 GitHub Releases에서 시스템에 맞는 ZIP을 받아 SHA-256 체크섬을 확인합니다. GitHub 로그인은 필요 없습니다. Windows에서는 Windows 실행 파일 연동을 켠 WSL 2에서 실행하거나 Windows ZIP을 직접 받으세요.

```sh
brew update
brew install 2lab-ai/tap/zrelay
zrelay
```

Homebrew에서 `No available formula` 오류가 나거나 `zwallet`을 추천하면 `brew update`로 탭을 갱신한 다음 설치를 다시 시도하세요. 계속 실패하면 `brew tap-info 2lab-ai/tap`으로 등록된 탭을 확인하세요.

<a id="windows-app-ko"></a>

#### Windows 앱

창에는 상태와 다음에 할 일, **이 노트북**에서 **휴대폰**과 **인터넷**까지의 경로가 보입니다. 모든 앱으로 연결된 동안에는 현재 속도와 휴대폰 응답 시간, 열린 연결 수도 표시합니다. 줄표는 최근 값이 없다는 뜻입니다. **인터넷**은 열린 연결로 데이터가 오가면 **사용 중**으로 바뀝니다. 시험용 사이트에는 접속하지 않습니다.

휴대폰에서 **한 번 승인**을 누른 다음 Windows 권한 창에서 `zRelay-Connect`를 허용하세요. 이 권한은 **연결 해제**를 누르거나 앱을 종료할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다. 권한 창이 안 보이면 작업 표시줄에서 깜박이는 방패를 찾으세요.

**끊긴 연결은 자동으로 돌아옵니다.** 권한은 다시 묻지 않습니다. 창에는 **다시 연결 중…**과 이유, 끊긴 뒤 지난 시간이 보입니다. 오래 걸리면 **지금 다시 시도**로 기다리는 시간을 줄일 수 있습니다. 휴대폰에서 공유를 새로 시작했다면 휴대폰에서 이 노트북을 다시 승인하세요. Windows가 권한을 다시 묻는 때는 다른 휴대폰을 등록한 뒤, 그리고 권한을 거절했거나 노트북에 문제가 생긴 뒤 **다시 시도**를 누를 때뿐입니다.

창을 닫거나 최소화해도 연결은 유지됩니다. 상태는 알림 영역의 아이콘에 표시됩니다. 아이콘을 누르면 창이 열리고, 오른쪽 클릭하면 연결, 연결 해제, 종료를 고를 수 있습니다. **zRelay 종료**를 누르면 연결을 끊고 네트워크 설정을 되돌립니다.

| 창에 보이는 상태 | 할 일 |
|---|---|
| **휴대폰 승인 대기 중** | 양쪽 화면의 Connect 기기 코드와 노트북 IP가 같을 때만 휴대폰에서 **한 번 승인**을 누르세요. |
| **휴대폰을 찾지 못함** | 휴대폰에서 공유를 켜고 노트북을 그 Wi-Fi에 연결하세요. 휴대폰을 바꿨다면 **다른 휴대폰 등록**을 누르세요. |
| **다시 연결 중…** 또는 **다시 시도 중…** | 처음에는 기다리면 됩니다. 계속되면 휴대폰이 가까이 있고 공유 중인지 확인하세요. |
| **네트워크 경로를 설정하지 못함** 또는 **DNS를 설정하지 못함** | 다른 VPN을 끄세요. 노트북은 계속 시도합니다. **지금 다시 시도**를 누르면 기다리는 시간이 줄어듭니다. |
| **네트워크 어댑터가 시작되지 않음** | ZIP의 파일을 모두 한 폴더에 두고 다른 VPN을 끄세요. |
| **휴대폰 데이터 한도 도달** 또는 **휴대폰에서 승인할 수 없음** | 데이터 한도를 늘리거나 **모든 앱**을 켜고 공유를 다시 시작하세요. 노트북이 바뀐 설정을 자동으로 알아차립니다. |
| **승인을 확인하지 못함** | 이 IP에 이전 승인이 남아 있을 수 있습니다. 휴대폰에서 이 노트북을 **차단**했다가 **차단 해제**한 뒤 새 요청을 승인하세요. |
| **휴대폰에서 차단됨** | 휴대폰의 zRelay에서 이 노트북의 **차단 해제**를 누른 뒤 **다시 시도**하세요. |
| **Windows 권한 필요** 또는 **노트북 설정이 끝나지 않음** | **다시 시도**를 누르고 Windows가 물으면 `zRelay-Connect`를 허용하세요. |
| **네트워크 설정 복구를 확인하지 못함** | **다시 시도**를 누르세요. zRelay 없이도 인터넷이 안 되면 Windows를 다시 시작하세요. |

CLI는 `zrelay-connect`로 실행할 수 있습니다. Mac Wi-Fi 자동 설정 스크립트는 ZIP에 있습니다.

<a id="mac-status-ko"></a>

### Mac 메뉴 막대

메뉴 막대에 zRelay 기호와 왕복 시간(ms)이 표시됩니다. 확인할 일이 생기면 숫자 대신 짧은 표시가 나옵니다. 누르면 전체 상태를 볼 수 있습니다. VoiceOver로 연결 상태와 구간별 최근 결과를 들을 수 있습니다.

| 기호 옆 표시 | 뜻 |
|---|---|
| 숫자 | 휴대전화까지의 최근 왕복 시간입니다. Tailscale 기기를 선택했다면 그 기기까지의 시간입니다. 1초 이상은 `s`로 표시합니다. |
| `>3 s` | 지금 보낸 ping을 3초 넘게 기다리고 있습니다. |
| × | 휴대전화나 선택한 기기가 최근 확인에 응답하지 않았습니다. |
| – | 최근 결과가 없습니다. |
| 삼각형과 휴대전화 | 휴대전화가 두 번 연속 응답하지 않았습니다. 계속 확인합니다. |
| 삼각형과 지구본 | 인터넷이 응답하지 않거나 로그인이 필요합니다. |
| 삼각형과 점 격자 | Tailscale 연결이 끊겼거나 선택한 기기가 계속 응답하지 않습니다. |
| 삼각형 | 연결이 멈췄습니다. 메뉴에서 이유를 확인하세요. |
| 열쇠 | 휴대폰에서 이 Mac을 승인하세요. |
| 점 세 개 | 휴대폰을 찾거나 연결하는 중입니다. |
| 둥근 화살표 | 자동으로 다시 연결하거나 연결 상태를 확인하는 중입니다. |

기호만 흐리게 보이면 연결되지 않은 상태입니다.

**패널 읽기** · 맨 위 줄에서 연결이 정상인지 확인하세요. 가장 큰 숫자가 현재 왕복 시간이고 옆에 최근 응답이 나옵니다. 그 아래에는 이 Mac에서 **휴대전화**, **인터넷**, **Tailscale**로 이어지는 선이 있습니다. 구간마다 상태와 최근 값, 확인한 지 얼마나 됐는지 표시합니다. 선 위의 빨간 ×가 끊긴 곳입니다. **이 Mac** 옆의 속도는 zRelay 통신량만 나타냅니다.

**연결이 끊기면** 휴대폰이 돌아오는 대로 zRelay가 자동으로 다시 연결합니다. **연결 해제**를 누르거나 앱을 종료하기 전까지 같은 휴대폰이면 버튼을 누르거나 암호를 입력할 필요가 없습니다. 휴대폰에서 공유를 새로 시작했다면 휴대폰에서 이 Mac을 다시 승인하세요. 휴대폰이 연결을 거절하거나 macOS 권한 창을 취소하면 재시도를 멈추고 이유를 표시합니다.

**암호 없이 다시 시도** · 터널이 연결된 동안 **연결 다시 시도**를 누르면 관리자 승인을 유지한 채 다시 연결합니다. 휴대전화, 인터넷, Tailscale, 선택한 기기가 응답하지 않거나 느리면 메뉴 맨 위로 올라옵니다. **연결 해제**를 누르면 승인도 끝나므로 다음에 **연결**할 때 암호를 묻습니다.

**기기 확인** · Homebrew Tailscale이 실행 중일 때 **Tailscale 기기 선택…**에서 이름을 고르거나 `100.64.0.0/10` 범위의 Tailscale IPv4 주소를 입력하고 **ping 시작**을 누르세요. 약 5초마다 ICMP 요청을 보냅니다. 앞선 검사가 진행 중이면 끝날 때까지 기다립니다. 응답을 받으면 경로를 별도로 확인해 직접 연결인지 **DERP**를 경유하는지 중계 지역과 함께 표시합니다. 두 검사 사이에 경로가 바뀔 수 있습니다. 기기 응답만으로는 인터넷 접속 여부나 사용한 회선을 알 수 없습니다. **기기 ping 중지**나 **zRelay 종료**를 누르면 선택과 기록이 지워집니다. 중계 연결만 해제하면 검사는 계속됩니다.

**인터넷 확인** · **인터넷** 옆의 **확인**이나 메뉴의 **네트워크 및 ping 새로 고침**을 누르면 Google과 Cloudflare에 HTTPS HEAD 요청을 보냅니다. 앱을 시작할 때 **HTTPS 자동 확인**은 꺼져 있습니다. 켜면 30초마다 요청합니다. 두 곳 모두 HTTP 204가 오면 ✓가 표시됩니다. 한 곳만 성공하면 **일부만 응답**으로 표시합니다. 리디렉션은 로그인이 필요하다는 신호일 수 있습니다. 모바일 데이터를 사용할 수 있습니다. [개인정보 처리방침](../PRIVACY.md#zrelay-개인정보-처리방침)

**네트워크 상세 정보…**에서 최근 10회 측정값과 시각, 평균·최소·최대, 시간 초과 횟수, 인터페이스와 경로, TCP·UDP 연결 수, 누적 통신량, 두 사이트의 HTTPS 결과를 확인하세요. 평균은 응답이 온 경우만 계산합니다. 시간 초과는 ×가 든 빈 막대로, 결과가 없는 시도는 점으로 표시합니다. 오래된 값은 사라집니다. 휴대전화는 9초, Tailscale은 25초, 선택한 기기는 35초, 인터넷은 45초입니다. Finder나 Spotlight에서 `zRelay.app`을 다시 열어도 이 창이 나옵니다.

**구간 비교** · 휴대전화 응답은 빠른데 선택한 기기만 느리면 경로를 확인하고 다른 기기와 비교하세요. 둘 다 느리면 Wi-Fi를 확인하고 휴대전화 화면을 켰을 때와 잠갔을 때의 응답 시간을 비교하세요.

**Tailscale**은 zRelay가 임시 IPv4 기본 경로를 유지하는 동안 휴대폰을 거칩니다. zRelay는 연결할 때마다 이 경로를 요청하고, Tailscale은 상태만 읽을 뿐 설정을 바꾸지 않습니다. 이더넷 같은 다른 연결이 기본 경로를 쓰고 있으면 Tailscale 구간에 **다른 망을 쓸 수 있음**이 표시됩니다. **Tailscale 제어 경로 검사…**는 이 경로를 쓰는 동안 메뉴에 나타납니다.

**카메라 영역이 있는 Mac**에서는 메뉴 막대 자리가 부족할 수 있습니다. 항목이 가려졌다고 macOS가 알리면 숫자를 빼고 기호만 표시합니다. 기호까지 가려지면 카메라 영역 바로 아래에 작게 표시합니다. 메뉴에서 **카메라에 가리면 아래에 표시**를 꺼도 됩니다. 둘 다 보이지 않으면 `zRelay.app`을 다시 열어 상세 창의 **메뉴** 버튼을 사용하세요.

### 모든 앱

zRelay용으로 바꾼 프록시나 PAC 설정을 먼저 원래대로 돌리세요. 이 모드에서는 프록시를 설정할 필요가 없습니다. **모든 앱**이 꺼져 있다면 공유를 종료하고 이 스위치를 켠 뒤 다시 시작하세요. 이 스위치는 **프록시 자동 검색**과 **TCP·UDP와 ping**을 함께 켭니다. 끄면 앞서 선택한 설정으로 돌아갑니다. 공유 범위가 바뀌면 안내를 확인하고 다시 동의하세요.

<a id="mac-wi-fi-ko"></a>

#### Mac 자동 설정

**로그인할 때 자동으로 연결하려면** 메뉴 막대 앱의 연결을 해제하고 휴대폰의 안내 페이지에서 ZIP을 받으세요. 등록한 휴대폰의 Wi-Fi에 접속하면 Connect가 macOS 관리자 권한 창을 띄웁니다. macOS의 캡티브 포털 감지나 자동 프록시 인식은 필요 없습니다.

1. **Connect를 계속 쓸 폴더에 두세요.** 휴대폰의 전용 Wi-Fi에 연결한 뒤 검증한 Mac용 ZIP을 `~/Applications` 같은 로컬 폴더에 푸세요. 파일을 함께 두고 옮기지 마세요. [로그인 시 브라우저 자동 실행](#로그인할-때-자동-실행하기)을 켜 뒀다면 먼저 작업을 저장하고 Connect 폴더에서 `./zRelay-Connect -autostart disable`을 실행하세요.
2. **휴대폰을 등록하세요.** `zRelay.command`를 열고 **자동 설정**을 선택하세요. 처음 등록할 때 휴대폰의 **휴대전화 코드 · 터미널, Windows 및 Linux**에서 12자리를 확인하고 Connect에 입력하세요.
3. **Mac을 등록하세요.** 휴대폰에서 해당 IP 옆의 **이 Mac 기억**을 누르세요. Mac의 IP와 기기 코드(예시 `AAAA-BBBB-CCCC`)가 두 화면에서 모두 일치할 때만 **기억하고 승인**을 누르세요. **한 번 승인**은 이번 공유에만 적용됩니다.
4. **연결을 허용하세요.** 연결을 요청한 뒤 macOS 관리자 권한 창이 뜨면 Touch ID 또는 관리자 암호로 승인하세요. 관리자 암호는 macOS 권한 창에만 입력하세요. Connect는 이 암호를 받거나 저장하지 않습니다.

**다음부터는** 휴대폰에서 **모든 앱**을 켠 채 Wi-Fi를 열고 Mac을 연결하세요. [고정 Wi-Fi](#암호와-화면-잠금)를 사용하고 Mac의 Wi-Fi 자동 연결을 켜 두면 편합니다. 처음 설정할 때와 Mac 사용자 로그인 시에 사용자별 LaunchAgent가 실행되어 연결을 기다립니다. Connect가 등록한 휴대폰의 서명을 확인하고, 휴대폰이 등록한 Mac의 서명을 확인해 해당 IP를 승인합니다. 연결할 때마다 macOS 권한 창에서 승인하세요. 휴대폰의 미사용 시간 제한으로 승인이 만료되면 해당 공유 중에는 IP를 다시 승인하세요.

**재시도하거나 해제하려면** `zRelay.command`를 다시 열고 **재연결**, **자동 해제**, **취소** 중 하나를 선택하세요. Mac에서 자동 설정을 해제해도 휴대폰에는 등록 정보가 남습니다. 휴대폰에서 **기억한 Mac → 잊기**를 누르면 등록 정보가 삭제되고 현재 연결도 종료됩니다. 등록된 Mac으로 확인된 기기를 **차단**해도 등록이 해제되고 연결이 종료됩니다.

**권한 창이 뜨지 않으면** 휴대폰 공유 모드와 Mac의 Wi-Fi, 등록 상태를 확인하세요. Mac의 시스템 설정에서 로컬 네트워크 권한과 로그인 항목을 확인하고 작업을 저장한 뒤 **재연결**을 시도하세요. Mac용 파일에는 Apple 공증이 없습니다. macOS가 실행을 차단하면 보안 설정을 유지하고 [PAC로 웹에 접속](#웹-프록시)하세요. 자동 권한 창과 연결 동작은 실제 Mac에서 아직 검증하지 않았습니다.

#### 수동 연결

Mac에서 자동 설정을 사용 중이라면 먼저 `zRelay.command`를 다시 열고 **자동 해제**를 선택하세요.

| 노트북 | ZIP 압축을 푼 뒤 실행하는 방법 | 준비 사항 |
|---|---|---|
| macOS | `zRelay.command`에서 **이번만**을 선택하거나 `./zRelay-Connect` 실행 | 시스템 권한 요청 승인 |
| Windows | PowerShell에서 `.\zRelay-Connect.exe` 실행 | Windows 10 버전 2004 이상. 동봉한 Wintun 파일과 실행 파일을 같은 폴더에 두고 사용자 계정 컨트롤(UAC) 요청을 승인하세요. |
| Linux | `./zRelay-Connect` 실행 | IPv6를 켜고 `pkexec`, `iproute2`, `resolvectl`, systemd-resolved의 로컬 DNS 스텁을 준비하세요. |

1. 위 표에 따라 Connect를 실행하세요. 처음 등록할 때 [휴대폰의 12자리 코드](#manual-pairing-ko)를 입력하세요. Connect가 휴대폰 응답의 서명을 확인합니다.
2. 임시 Connect 기기 코드와 노트북의 Wi-Fi IP를 휴대폰의 요청과 대조하고 **한 번 승인**을 누르세요. 연결할 때마다 노트북에서 관리자 권한을 허용하세요. **모든 앱 연결 완료**가 뜨면 Connect를 켜 두세요.
3. 새 웹사이트를 열거나 평소 쓰던 SSH로 접속하세요. 설정이 실패하면 위 준비 사항과 VPN 경로 충돌을 확인하고 `r`과 Enter를 눌러 재시도하세요.
4. 종료할 때는 `q`와 Enter를 누르세요. Connect가 임시 경로와 DNS 설정을 정리하면 폰에서 **공유 종료**를 누르세요. 노트북 한 대만 끊으려면 해당 IP 옆의 **차단**을 누르세요.

#### ping과 Tailscale

자동 설정이나 수동 연결을 마친 뒤 다음 순서로 확인하세요. 휴대폰 연결만 시험하려면 노트북에서 다른 인터넷 연결을 끄고 휴대폰에서 해당 노트북의 사용량 변화를 확인하세요.

1. `curl -I https://example.org`로 DNS와 HTTPS를 확인하세요. Windows PowerShell에서는 `curl.exe`를 사용하세요. `ping 1.1.1.1`로 공인 주소의 ICMP Echo를 확인하세요. 일부 회선은 Echo를 차단합니다.
2. Tailscale을 쓴다면 기본 경로 충돌을 피하도록 종료 노드(Exit node)를 끄고 모든 앱 연결을 마친 뒤 Tailscale을 시작하세요. Tailscale CLI에서 `tailscale status`로 온라인 기기를 찾고 아래 `PEER`를 해당 기기의 Tailscale IP로 바꾸세요.
3. `tailscale ping --until-direct=false --c=3 PEER`로 직접 연결 또는 중계 경로를 확인하세요. `tailscale ping --tsmp --c=2 PEER`로 WireGuard 통신을, `ping PEER`로 운영체제의 Echo 응답을 확인하세요. 마지막 검사는 상대 기기의 방화벽이나 네트워크 접근 정책이 차단할 수 있습니다. [Tailscale 연결 진단](https://tailscale.com/docs/reference/troubleshooting/network-configuration/tcp-connection-two-devices)

**Homebrew Tailscale을 쓰는 Mac**에서 웹은 열리는데 제어 서버에 연결하지 못하면 수동으로 실행한 Connect에서 `q`와 Enter를 눌러 종료하세요. 휴대전화의 모든 앱 모드를 유지하고 압축을 푼 폴더에서 `zRelay-Tailscale.command`를 열거나 `./zRelay-Connect -lang ko -mac-primary`를 실행한 뒤 임시 IPv4 기본 경로 적용을 승인하세요. 등록한 휴대전화가 현재 Wi-Fi 게이트웨이일 때만 작동합니다. 휴대전화와의 통신은 Wi-Fi로 유지하며 종료하면 임시 기본 경로를 해제합니다. Tailscale 재시작, 로그인, 계정 전환은 수행하지 않습니다. 연결 중 `Check.command`를 여세요. `SystemDial connected=true`이면 제어 서버 TCP 연결에 성공한 것입니다. 로그인과 기기 간 통신은 별도로 확인해야 합니다. 로그인이 필요하다고 표시되면 새 로그인을 시작하기 전에 `tailscale switch --list`로 저장된 계정을 확인하세요. 일반 모드로 돌아가려면 종료하고 옵션 없이 다시 실행하세요.

상대 기기가 응답해도 어느 인터넷 회선을 썼는지는 따로 확인해야 합니다. macOS의 Tailscale 앱은 [특정 인터페이스로 통신 경로를 고정](https://github.com/tailscale/tailscale/issues/21198)할 수 있습니다. 실제 Mac에서 zRelay를 통한 Tailscale 연결은 아직 검증하지 않았습니다.

#### 연결 범위

Connect는 가상 인터페이스(TUN)를 통해 공인 IPv4 및 IPv6(`2000::/3`) 목적지로 나가는 TCP·UDP 1~65535번 포트와 ICMP Echo를 전달합니다. 웹 설정과 관계없이 80번과 443번도 포함합니다. Cloudflare DNS(`1.1.1.1`, `1.0.0.1`)를 설정하며, 앱 자체 DNS 설정이나 더 구체적인 경로가 우선할 수 있습니다. VPN 암호화를 추가하지 않으므로 자체 암호화를 지원하는 앱을 사용하세요.

양쪽이 지원하면 **모든 앱**에서 같은 노트북 출발지 포트와 IP 버전으로 여러 공인 목적지에 보낸 UDP 통신이 휴대전화 소켓 하나를 함께 쓸 수 있습니다. 휴대전화는 실제로 요청한 주소와 포트에서 온 응답만 받습니다. Mac 상세 정보의 UDP 옆에 **공유**가 표시되면 이 기능을 사용할 수 있는 상태입니다. 그 외에는 개별 소켓을 쓸 수 있습니다. 통신사가 공인 포트를 바꾸거나 UDP를 차단할 수 있어 Tailscale 직접 연결을 보장할 수 없습니다.

노트북에서 보낸 ping의 데이터는 노트북에 남습니다. 폰이 실제 대상에서 일치하는 Echo 응답을 받은 경우에만 Connect가 응답합니다. 원시 IP 패킷 전달, traceroute, 외부에서 들어오는 포트 개방은 지원하지 않습니다. [연결 원리](HOW-IT-WORKS.ko.md#모든-앱)

### 웹 프록시

원래 프록시 설정을 기록한 뒤 안내 페이지에서 `/proxy.pac`로 끝나는 PAC 주소를 복사해 아래 경로에 입력하세요. 수동 설정을 선택했다면 HTTP 및 HTTPS 프록시 서버에 휴대폰의 IP와 포트를 입력하세요. 한 번에 한 가지 방법만 쓰세요. 휴대폰에서 노트북 IP를 대조하고 **웹 승인**을 누르세요.

| 운영체제 | PAC 주소를 입력할 위치 |
|---|---|
| macOS | 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → 자동 프록시 구성 |
| Windows | 설정 → 네트워크 및 인터넷 → 프록시 → 설정 스크립트 사용 |
| Linux(GNOME) | 네트워크 → 네트워크 프록시 → 자동 |

새 HTTPS 사이트를 열어 연결을 확인하세요. 웹 프록시의 초기 설정은 HTTPS 443번과 HTTP 80번입니다. 저장된 설정은 유지됩니다. 일반 HTTP는 요청과 응답 내용이 노출될 수 있습니다. 웹 게스트의 일반 HTTP를 끄려면 **설정 → 프록시**에서 HTTP를 끄고 저장한 뒤 공유를 다시 시작하세요. 전용망의 안내 페이지는 계속 열립니다. 웹 승인으로 다른 포트나 UDP, ping은 허용되지 않습니다.

**사용을 마치면** 휴대폰에서 **공유 종료**를 누르고 노트북의 프록시 설정을 원래대로 복원하세요. 한 기기만 끊으려면 해당 IP 옆의 **차단**을 누르세요. 같은 IP가 다른 기기에 배정될 수 있으니 사용하지 않는 주소는 차단하세요.

### 포트 전달

1. **설정 → 자동 연결 → 프록시 자동 검색**을 끄고 **프록시 → TCP·UDP와 ping**을 켜세요. 저장한 뒤 공유를 다시 시작하세요. 노트북에서 전용 Wi-Fi에 연결하고 노트북 접속 주소를 여세요.
2. 다운로드 전에 휴대폰에서 대기 중인 노트북 IP를 대조하고 **노트북 수동 승인… → 모든 포트 허용**을 누르세요. 이 IP에 공인 주소의 모든 TCP·UDP 포트와 ping을 허용합니다. 이미 **웹 승인**을 눌렀다면 해당 IP를 차단했다가 해제하고 안내 페이지를 새로고침하세요. 필요하면 ZIP을 받아 검증하세요. 아래 명령은 페어링을 거치지 않습니다.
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

1. **자동 검색을 켜세요.** 브라우저 전용으로 쓸 때는 **설정 → 프록시 → TCP·UDP와 ping**을 끄세요. 휴대폰의 **설정 → 자동 연결**에서 **프록시 자동 검색**과 **연결 안내 자동 열기**를 켜고 저장하세요. 이미 공유 중이라면 다시 시작하세요. 자동 검색을 켜면 이 Wi-Fi에 연결된 기기가 승인 전에도 앱 설치별 공개 키를 요청할 수 있습니다.
2. **휴대폰에서 파일을 받으세요.** 전용 Wi-Fi에 연결한 뒤 폰에 표시된 `http://` 주소를 열고 노트북 IP를 대조해 **웹 승인**을 누르세요. **zRelay Connect 다운로드**에서 운영체제를 확인하고 [프로세서를 선택](PROXY-SETUP.ko.md#휴대폰에서-connect-받기)하세요. 인터넷 없이도 휴대폰에서 ZIP을 바로 받을 수 있습니다. 로컬 HTTP 다운로드는 암호화되지 않으므로 압축을 풀기 전에 폰의 **Connect 다운로드 검증**에서 해시를 확인하거나 별도로 신뢰할 수 있는 경로에서 [해당 릴리스](https://github.com/2lab-ai/zrelay/releases)의 SHA-256을 확인해 대조하세요.
3. **Connect를 실행하세요.** 계속 사용할 폴더에 압축을 풀고 그 폴더에서 터미널을 열어 아래 명령을 실행하세요. 노트북용 파일에는 Apple 공증과 Windows 게시자 서명이 없습니다. 실행이 차단되면 보안 설정을 유지하고 PAC를 사용하세요.
4. **터미널에서 등록하세요.** 처음 등록할 때 휴대폰의 12자리 코드를 입력하세요. Connect가 응답의 서명을 확인합니다. 승인 요청이 뜨면 노트북 IP를 대조해 **웹 승인**을 누르세요. 전용 브라우저에는 터미널을 사용하세요.

| macOS 또는 Linux 터미널 | Windows PowerShell |
|---|---|
| `./zRelay-Connect -lang ko` | `.\zRelay-Connect.exe -lang ko` |

**안내 페이지가 안 열리면** 자동 연결의 두 항목을 확인하고 설정을 바꿨다면 공유를 다시 시작하세요. Connect에서 `r`과 Enter로 재시도하거나 전용 창에 폰이 표시한 주소를 입력하세요. Linux에서는 Chrome, Chromium 또는 Edge를 `/usr/bin`에서 실행할 수 있는지 확인하세요.

**Mac의 자동 프록시 인식**은 네트워크를 통해 설정 파일을 찾습니다. zRelay는 로컬 80번 포트를 쓸 수 있으면 `/wpad.dat`를 제공하지만 네트워크의 자동 검색 설정은 바꾸지 않습니다. Mac에서 파일을 찾지 못하면 [PAC 주소를 입력](PROXY-SETUP.ko.md#pac-주소로-연결하기)하거나 Connect를 사용하세요. 두 방법 모두 80번 포트 없이 작동합니다.

### 로그인할 때 자동 실행하기

**아래 명령은 macOS와 Windows에서 전용 브라우저를 자동으로 엽니다.** 모든 앱을 사용하려면 브라우저 자동 시작을 해제한 뒤 [Mac 자동 설정](#mac-wi-fi-ko) 또는 수동 연결을 사용하세요.

브라우저를 자동 실행하려면 휴대폰을 페어링한 뒤 **실행 중인 Connect 터미널**에 **`login on`**을 입력하고 Enter를 누르세요. `login status`로 확인하고 `login off`로 해제하세요. 세 명령 모두 현재 창을 유지하며, 터미널에서 일반 브라우저 모드로 직접 실행했을 때만 작동합니다.

다음 로그인부터 Connect가 등록한 휴대폰의 Wi-Fi를 기다렸다가 전용 브라우저를 엽니다. 실행 파일을 옮기지 마세요. 노트북에서 Wi-Fi 자동 연결도 켜 두면 편합니다. 공유를 다시 시작하면 IP를 새로 승인해야 합니다.

이미 로그인 시 자동으로 시작했다면 별도 터미널에서 [운영체제별 명령표](#start-at-login)를 사용하세요. `status`는 상태 확인, `reconnect`는 창 재연결, `stop`은 이번 로그인 동안 종료, `disable`은 종료와 자동 시작 해제입니다. **전용 창이 닫히기 전에 작업을 저장하세요.** 수동 실행이나 `-system`, `-restore`, `-forget`을 사용하려면 먼저 자동 실행 중인 Connect를 종료하세요.

### 암호와 화면 잠금

시작할 때 Wi-Fi Direct 응답을 최대 45초 기다립니다. Android가 이전 그룹 정보를 계속 반환하면 소유권과 저장된 이름·암호, 접속 기기 유무, 인터페이스 비활성 상태를 두 차례 확인합니다. 조건이 맞으면 공유를 다시 요청합니다. 시스템이 거절하면 잠시 후 다시 시도하세요.

화면 잠금 중 Android가 그룹 정보를 숨기더라도 기존 인터페이스와 주소, 서브넷, 프록시가 정상이고 소유권 변경이 감지되지 않으면 공유와 승인을 유지합니다. 재확인 중에는 기존 전송을 유지하고 새 연결과 승인만 보류합니다. 연결된 기기가 0대여도 정상입니다. 다른 네트워크로 바뀐 것이 확인되면 공유를 중단합니다.

Wi-Fi Direct 그룹이나 제어 채널이 끊기면 실행 중인 서비스가 저장된 이름과 암호로 복구를 시도합니다. **고정 Wi-Fi**와 **잠금 상태에서 공유 유지**를 사용하고, 폰의 Wi-Fi가 켜져 있어야 합니다. 공유를 시작한 뒤 설정을 바꿨거나 앱의 데이터 한도 또는 종료 시간을 지정했다면 다시 열지 않습니다. 재시도 간격은 1초, 3초, 8초이며 1분 이상 유지되면 다시 최대 세 번 시도할 수 있습니다. 그룹을 다시 열면 필요한 경우 노트북에서 Wi-Fi에 다시 연결하고 승인 요청이 뜨면 모든 앱은 기기 코드와 IP를, 웹은 IP를 대조해 다시 승인하세요. 등록한 Mac은 자동으로 승인을 요청할 수 있습니다. 끊긴 다운로드는 다시 시작해야 할 수 있습니다. 공유 종료를 누르면 복구도 취소됩니다.

**설정 → 화면 잠금 → 연결 기록**에서 최근 10건의 시각, 화면과 절전 상태를 확인하고 복사·삭제할 수 있습니다. 암호, 네트워크 이름, IP, 방문 기록은 저장하지 않습니다. [갤럭시 절전 예외 설정](https://www.samsungsvc.co.kr/solution/1307505)을 확인하세요. 절전 옵션이 켜져 있다는 사실만으로 원인을 단정할 수 없습니다.

- **설정 → 전용 Wi-Fi**에서 **Android 임시 핫스팟 사용**을 꺼 두면 Wi-Fi Direct의 이름과 암호를 재사용합니다. 암호는 폰에 암호화해 저장됩니다. **새 암호 만들기 → 만들기 → 저장**을 누르면 다음 공유부터 바뀝니다. 임시 핫스팟은 매번 새 암호를 발급하며, 끄면 기존 정보로 돌아갑니다.
- **화면 잠금 → 잠금 상태에서 공유 유지**는 기본으로 켜져 있고 배터리를 더 씁니다. 끊긴다면 **배터리 설정 열기**에서 zRelay를 찾아 제한 없는 사용을 허용하세요. Android 절전 정책에 따라 통신이 제한될 수 있습니다.
- Android는 앱을 삭제하면 앱별 배터리 예외를 지웁니다. 재설치한 뒤 zRelay의 **설정 → 화면 잠금 → 배터리 최적화 예외 요청**에서 시스템 확인을 승인하세요. 갤럭시는 별도로 **절전 예외 앱**에 zRelay를 추가해야 합니다.
- 최근 앱에서 닫아도 공유는 계속됩니다. 안드로이드가 앱을 종료해도 재부팅 전에는 복구될 수 있습니다. 저장된 Wi-Fi, 변경 없는 설정, 잠금 중 공유 유지가 필요하며 데이터 한도와 자동 종료는 꺼져 있어야 합니다. 복구 후 승인 대기 중인 기기를 다시 승인하세요. 앱이나 알림의 **공유 종료**는 공유를 완전히 끝냅니다.
- **기기와 시간 → 미사용 시 승인 만료**를 0으로 두면 공유 중 승인이 유지됩니다. IP가 재할당될 수 있으니 쓰지 않는 주소는 차단하세요. 자동 종료와 데이터 한도는 별개입니다. 데이터 한도는 모든 기기의 송수신량 합계로 계산해 통신사 집계와 다를 수 있습니다.
- **프록시 → 동시 TCP·UDP 연결**에서 모든 기기가 함께 쓰는 한도를 설정합니다. 기본값은 32,768개이며 16~32,768개로 바꿀 수 있습니다. 연결 수를 제한하려면 이 값을 낮추세요. 180초간 쓰지 않은 TCP 터널은 승인 상태와 별도로 닫힙니다.
- **모든 앱**에서 Connect는 휴대폰과 맺은 최대 네 개의 Wi-Fi 연결로 여러 통신을 함께 전달합니다. 휴대폰이 다중화를 지원하지 않으면 개별 터널을 사용합니다. 개별 연결은 설정값과 192개 중 더 낮은 쪽이 한도입니다. UDP 소켓을 공유해도 목적지별 연결은 각각 한도에 포함됩니다. 메모리와 열 수 있는 파일 수, 통신사와 목적지 서버의 제한에 따라 실제 연결 수는 더 적을 수 있습니다. 동시 연결 3만 개는 호스트 내부의 루프백 시험에서 확인했으며 Android 실기기에서는 아직 확인하지 않았습니다.
- Connect는 DNS 조회와 새 TCP 연결을 위해 여유를 두고, 연결이 몰리면 쓰지 않는 UDP 터널을 정리합니다. 한도에 도달해도 Connect를 켜 두세요. 다른 전송이 끝나면 **다시 연결**을 누르지 않고 시간 초과가 뜬 앱에서 요청만 다시 시도하면 됩니다.
- UDP 응답이 6초간 없으면 Connect가 서명된 HTTP 응답을 확인합니다. 어댑터와 IP가 유지되면 마지막 확인 후 전용 창은 최대 90초, 시스템 프록시 모드는 약 12초 기다립니다. 어댑터나 IP가 바뀌면 더 일찍 종료될 수 있습니다.

**연결을 끊기 전에 저장하세요.** 수동 실행 중 `q`와 Enter로 종료합니다. 브라우저 모드에서는 종료하거나 연결이 끊기면 전용 창이 닫히고 임시 프로필이 삭제됩니다.

### 승인했는데 사이트가 안 열릴 때

**승인**은 폰이 노트북에 사용을 허락했다는 뜻입니다. 프록시를 설정한 브라우저에서 새 HTTPS 사이트를 연 뒤 안내 페이지의 **이 노트북의 웹 연결**이나 폰의 IP별 수치를 확인하세요. **example.com 열기**를 누르면 외부로 연결해 데이터가 소모될 수 있습니다.

| 변화 | 확인할 내용 |
|---|---|
| 요청 수 그대로 | 캐시나 기존 터널을 쓰고 있을 수 있습니다. 프록시 설정을 확인하고 다른 사이트를 열어 보세요. 브라우저 모드라면 전용 창을 사용하세요. 모든 앱 모드라면 Connect 실행 상태와 관리자 권한 승인을 확인하세요. |
| DNS 또는 허용 주소 없음 | 도메인 조회에 실패했거나 허용된 공개 주소가 없습니다. 폰의 연결망과 VPN을 확인하세요. |
| TCP 연결 실패 | 폰에서 목적지에 연결하지 못했습니다. 폰 브라우저로 같은 사이트를 열어 보세요. |
| 연결 후 응답 없음 | 연결 후 아무 데이터도 받기 전에 닫혔습니다. |
| 응답 증가 | TLS 협상 메시지만 받은 상태일 수도 있습니다. 실제 페이지도 확인하세요. |

같은 IP의 다른 앱과 탭도 합산되며 방문 주소는 저장하지 않습니다. 차단하거나 공유를 종료하면 통계가 초기화됩니다. 승인된 노트북에서 안내 주소의 `/diagnostics`로 같은 정보를 볼 수 있습니다. 조회로 승인 기간이 늘어나지는 않습니다.

### 화면 잠금 진단

최초 등록을 마치고 자동 연결을 켠 뒤 폰의 Wi-Fi에 연결하세요. Connect 폴더에서 별도 터미널을 열어 아래 중 **한 가지**를 실행하세요. 브라우저나 프록시 설정은 바뀌지 않습니다. 인터넷 확인은 HTTPS를 켜고 노트북을 승인한 뒤에 사용하세요. **모바일 데이터 요금이 발생할 수 있습니다.**

| 진단 | macOS 또는 Linux | Windows PowerShell |
|---|---|---|
| 로컬 연결만 확인 | `./zRelay-Connect -check 2m -lang ko` | `.\zRelay-Connect.exe -check 2m -lang ko` |
| 로컬 연결과 웹 확인 | `./zRelay-Connect -check 30m -check-web https://example.com/ -lang ko` | `.\zRelay-Connect.exe -check 30m -check-web https://example.com/ -lang ko` |
| 속도 한 번 측정 | `./zRelay-Connect -check 2m -check-url https://example.com/file.bin -lang ko` | `.\zRelay-Connect.exe -check 2m -check-url https://example.com/file.bin -lang ko` |

- **로컬 연결.** 안내에 따라 폰을 잠그세요. 지정한 시간(`5s`~`60m`) 동안 3초마다 폰의 서명된 UDP·HTTP 응답을 확인합니다. 로컬 응답만으로 인터넷 연결을 판단할 수 없습니다.
- **웹 확인.** 30분 검사에서는 **시작·2분·30분**에 프록시를 통해 HTTPS HEAD 요청을 한 번씩 보냅니다. 첫 결과를 기준으로 잠금 후와 비교하세요. 2분 이하로 지정하면 시작과 종료 때만 검사합니다. 매번 같은 휴대폰과 공유 세션, Wi-Fi 연결을 확인하며 페이지 본문을 요청하지 않습니다. 마지막 검사는 최대 15초 더 걸릴 수 있습니다.
- **결과 해석.** 건너뛴 검사는 로컬 확인에 실패한 경우입니다. `CONNECT 403`이면 승인·HTTPS 설정·한도를 확인하고, `CONNECT 502`이면 [연결 단계별 수치](#승인했는데-사이트가-안-열릴-때)를 보세요. `CONNECT 200` 뒤에는 TLS와 사이트의 HTTP 코드를 확인하세요. `HTTP 405`도 서버가 응답했음을 뜻하며 HEAD를 거부한 경우일 수 있습니다. 검사 사이에 끊김이 없었다는 보장은 없습니다.
- **속도 측정.** 예시 파일 주소를 실제 공개 HTTPS 파일 주소로 바꾸고 **실행 전에 폰을 잠그세요.** 한 번만 다운로드하며 본문 최대 8 MiB와 추가 통신량이 발생합니다. `-check-url`과 `-check-web`은 하나만 쓰세요. 둘 다 계정 정보·포트·쿼리·프래그먼트가 없는 공개 HTTPS 주소를 사용하며 리디렉션을 따르지 않습니다.

### 직접 연결하거나 설정 복구하기

- 자동 탐색이 안 되면 `-host` 뒤에 폰의 사설 IPv4 주소를 넣어 실행하세요. 등록한 휴대폰인지 서명으로 확인합니다.
- `-system`은 확인을 받은 뒤 맥 Wi-Fi 또는 윈도우 사용자 프록시를 설정합니다. 기존 설정과 충돌하면 적용하지 않습니다. 비정상 종료 후에는 다른 Connect를 종료하고 `-restore`로 복구한 뒤 설정을 확인하세요.
- [PAC 또는 수동 연결](#첫-연결)은 휴대폰에 표시된 주소를 사용하세요. 공유를 마치면 노트북의 프록시 설정을 원래대로 복원하세요.
