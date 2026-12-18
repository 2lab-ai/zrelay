# Connect a laptop to zRelay

[한국어 안내](#한국어) · [First connection](#first-connection) · [Optional browser setup](#optional-browser-setup) · [Full tunnel](#full-tunnel) · [Start at login](#start-at-login) · [Screen lock test](#test-with-the-screen-locked)

Use an Android 11+ phone with internet access and a laptop browser. For an automatic browser window, [enable discovery](#optional-browser-setup) on the phone before starting Wi-Fi. For your current browser, follow the PAC steps below. Both start on the phone’s local setup page and work without an account.

For Git over SSH, UDP or apps that ignore proxies, use [Full tunnel](#full-tunnel). It needs administrator access on the laptop. The web options below work without it.

## First connection

1. **Start sharing.** Turn on Wi-Fi and mobile data on the phone. Turn off the system hotspot. In zRelay, tap **Start Wi-Fi**. Read the disclosure and tap **Agree and start** to proceed. On Android 11–12, turn on Location services and allow precise location for Wi-Fi setup. On Android 13+, allow Nearby devices.
2. **Join the private Wi-Fi.** Tap **Show** to see the password. Join the displayed network on your laptop. Stay connected even if it reports “No internet.”
3. **Approve the laptop.** In the laptop browser, type the full local address shown under **Open on your laptop**, including `http://` and the port. Match the laptop IP on that page with the request on the phone. Tap **Allow** for that IP. Repeat for each trusted device and each new session.
4. **Choose one method.** For [Connect](#optional-browser-setup), download the ZIP on this page. For PAC or manual setup, record the current laptop settings. Copy the PAC URL ending in `/proxy.pac` from the setup page and paste it into the field below. Alternatively, enter the displayed phone IP and port manually for HTTPS. Use one method at a time.

| System | Where to paste the PAC URL |
|---|---|
| macOS | System Settings → Network → Wi-Fi → Details → Proxies → Automatic proxy configuration |
| Windows | Settings → Network & internet → Proxy → Use setup script |
| Linux (GNOME) | Network → Network proxy → Automatic |

Open a fresh HTTPS site to check the connection. By default, zRelay forwards HTTPS on port 443. The phone’s local setup page works over HTTP even when public HTTP forwarding is off. If you need public HTTP on port 80, enable it under **Settings → Proxy**, save and restart sharing. Plain HTTP can expose request and response contents.

**When you finish**, tap **Stop sharing** on the phone and restore the laptop’s original proxy settings. To disconnect one laptop, tap **Block** next to its IP. An IP can be reassigned, so block unused addresses.

## Optional browser setup

**zRelay Connect** sets the proxy in a temporary Chrome or Edge window on macOS, Windows and Linux. Linux also supports Chromium. It leaves system proxy settings alone. If you used PAC or manual setup, restore your original settings first.

1. **Enable discovery.** In **Settings → Automatic setup**, turn on **Auto proxy discovery** and **Open the setup page**, then save. Restart sharing if it’s already running. Discovery is off by default. When enabled, devices on this Wi-Fi can request the installation’s public key before approval.
2. **Download from the phone.** Join the phone’s Wi-Fi, open its full local `http://` address and approve the matching laptop IP. Under **Download zRelay Connect**, confirm your OS and [choose the right processor](PROXY-SETUP.md#download-connect-from-the-phone). The phone serves the ZIP directly, even without internet. The local HTTP download is unencrypted. Check its SHA-256 using **Verify Connect download** on the phone or compare it with the [matching release](https://github.com/2lab-ai/zrelay/releases) through a trusted channel before running it.
3. **Run Connect.** Extract the ZIP to a permanent folder, open a terminal there and run the command below. Desktop builds lack Apple notarization and a Windows publisher signature. If blocked, leave security protections on and use PAC.
4. **Pair once.** Enter the 12-character code from the phone, then press Enter. Connect remembers the phone’s public key fingerprint and checks signed discovery replies. Keep Connect running. On later sessions, join the same Wi-Fi, check the IP on both screens and tap **Allow** on the phone.

| macOS or Linux terminal | Windows PowerShell |
|---|---|
| `./zRelay-Connect` | `.\zRelay-Connect.exe` |

**If the setup page stays closed**, check both switches and restart sharing after changing them. In Connect, press `r` then Enter to retry. If the window is open, type the phone’s address there. On Linux, check that Chrome, Chromium or Edge is available under `/usr/bin`.

**The Mac’s Auto proxy discovery switch** searches for a configuration file through the network. zRelay serves `/wpad.dat` on local port 80 when available, but leaves network discovery settings unchanged. If the Mac cannot find it, [paste the PAC URL](PROXY-SETUP.md#use-a-pac-url) or use Connect. Both work without port 80.

## Full tunnel

Choose this for applications that ignore proxy settings, such as a Git client using SSH on TCP port 22. It changes routes and DNS on the laptop. Connect runs in a terminal and does not need a browser window for this mode.

**Before you start**, exit any other Connect session and restore your usual proxy settings. Record your current DNS settings, including whether they are automatic. Verify the ZIP against **Verify Connect download** on the phone before extracting it. Use a trusted folder and a laptop where you may change network settings. Connect does not elevate itself.

| Laptop | Requirements | Run from the extracted folder |
|---|---|---|
| macOS | Administrator access, system networking tools | `sudo ./zRelay-Connect -full` |
| Linux | Root, `/dev/net/tun`, iproute2, systemd-resolved and `resolvectl` | `sudo ./zRelay-Connect -full` |
| Windows | Administrator PowerShell and [Wintun](https://www.wintun.net/) | `.\zRelay-Connect.exe -full` |

Windows needs the official `wintun.dll` signed by WireGuard LLC, matching the Connect executable’s architecture alongside the EXE. The ZIP does not include this DLL. If you cannot obtain it or security controls block execution, use the [web setup](#first-connection) instead.

1. **Start sharing.** On the phone, enable **Settings → Proxy → Full tunnel** and save. It is off by default. Enabling it also enables discovery and HTTPS. Restart sharing if necessary, review the notice and join the private Wi-Fi.
2. **Get Connect if needed.** If the laptop does not have Connect yet, open the phone’s local setup address and approve the matching laptop IP to [download the ZIP](PROXY-SETUP.md#download-connect-from-the-phone). Check the file before running it with elevated permissions.
3. **Pair in the terminal.** Run the command above. Read the network changes, type `yes` to confirm, then enter the phone’s 12-character code when prompted. Connect pins the public key fingerprint and verifies signed discovery responses. An administrator account can have a separate pairing record.
4. **Approve the laptop.** Compare its local IP with the pending request on the phone and tap **Allow** if needed. A paired phone still needs to authorize the IP for each session. Recheck every approved device because Full tunnel applies to all of them.
5. **Check and stop.** Keep the terminal open while using the app. Test a public HTTPS site and a known Git remote. When done, press `q` then Enter or Ctrl+C. Let Connect restore routes and DNS before you stop sharing on the phone. After an interruption, check the active routes and DNS settings.

**After a forced exit on macOS**, check [System Settings → Network → Wi-Fi → Details → DNS](https://support.apple.com/guide/mac-help/change-dns-settings-on-mac-mh14127/mac). Connect changes DNS on the Wi-Fi service. Restore the previous servers if they changed. If the service used automatic DNS, remove only the manual entry introduced by Connect. Linux and Windows apply DNS to the temporary adapter.

**DNS and scope.** Connect sets `1.1.1.1` as the default resolver for the tunnel. Append `-dns` followed by a trusted public IPv4 resolver address to change it. Apps with their own DNS settings may choose another resolver. The relay accepts outbound TCP and UDP on ports 1–65535 to public internet addresses. It does not provide private network access or incoming port forwarding. Real IPv4 echo requests depend on Android, the network and the target. A ping timeout alone does not establish that web access failed.

**Security.** The local link is private Wi-Fi without VPN encryption. The HTTP proxy switch does not block raw TCP port 80 or other cleartext protocols in this mode. Use HTTPS or SSH for sensitive traffic. Network policy, competing routes, driver availability or device restrictions may prevent a connection. Background applications can use mobile data.

## Start at login

**macOS and Windows only.** After pairing, type **`login on`** and press Enter **inside the running Connect terminal**. Use `login status` to check or `login off` to remove startup. These commands keep your current session open. They work in manual browser mode only.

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

If Android drops the group or its control channel, the running service can reopen **saved Wi-Fi** with the same name and password. Enable **Keep sharing when locked**. Automatic recovery requires unchanged settings, phone Wi-Fi on, no session data budget and no stop timer. There are up to three retries with 1, 3 and 8 second delays. Allow another set after a minute of stable sharing. If the group is rebuilt, reconnect the laptop if necessary and **approve its IP again**. Active downloads may need restarting. Stop cancels pending recovery.

**Settings → Screen lock → Connection history** keeps the last ten events on this phone with the screen and power state. Copy or clear them there. No passwords, Wi-Fi names, laptop addresses or browsing history are recorded. A power setting by itself cannot establish the cause. [Android Low Power Standby](https://developer.android.com/reference/android/os/PowerManager#isLowPowerStandbyEnabled()) can restrict the network of a running foreground service.

- **Settings → Screen lock → Keep sharing when locked** is on by default and uses extra battery. If traffic stops, open **Battery settings** and allow unrestricted use for zRelay if available. Android may still limit background activity.
- Closing the app from Recents keeps sharing active. If Android terminates it, recovery on the same boot requires saved Wi-Fi, unchanged settings, screen-off sharing enabled, no data limit and no stop timer. Approve each IP again after recovery. **Stop sharing** in the app or notification ends the session.
- Under **Devices and timers**, set **Idle timeout** to 0 to keep approvals for the session. Revoke unused addresses because IPs can be reassigned. Check the stop timer and data limit separately. The data limit counts relayed uploads and downloads across all devices. Your carrier’s figures may differ.
- Under **Proxy**, the default is 128 concurrent TCP connections across devices, adjustable from 16 to 192. One browser can use many connections. Retry a 503 after other transfers finish. Idle connections on web ports close after 180 seconds. Other TCP ports, including SSH on port 22, allow two hours of inactivity. Approval expiry can end a connection sooner.
- Connect tries signed HTTP checks after six seconds without UDP replies. On an unchanged link it waits up to 90 seconds after the last verified reply in browser mode or about 12 seconds in system mode. Losing the adapter or address can end the session sooner.

**Save before disconnecting.** Press `q` then Enter to quit a manual session. Exiting or disconnecting closes the dedicated window and removes its temporary profile.

## Web traffic

**Approved** means the phone granted access. Open a fresh HTTPS site in the browser using the proxy, then return to **This laptop’s web traffic**. You can also check the IP’s counters on the phone. **Open example.com** makes an external request and may use mobile data.

| What changed | What to check |
|---|---|
| Requests stayed flat | Try a new site to avoid the cache or a reused tunnel. Check the PAC or manual settings. If you use Connect, switch to its dedicated window. |
| DNS or Address | Lookup failed or no permitted public address remained. Check the active phone network, including VPN. |
| TCP fail | The phone could not connect. Try the same site in the phone browser. |
| No reply | The connection closed before any bytes came back. |
| Reply increased | Some bytes came back, possibly only a TLS message. Check the page itself. |

Counters include other tabs on that IP and omit destination names. Revocation or stopping sharing clears them. Approved laptops can read `/diagnostics` at the local setup address. Polling does not renew approval.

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

[첫 연결](#첫-연결) · [전용 브라우저 자동 설정](#전용-브라우저-자동-설정) · [전체 터널](#전체-터널) · [로그인 자동 실행](#로그인할-때-자동-실행하기) · [화면 잠금 진단](#화면-잠금-진단)

인터넷에 연결된 Android 11 이상 휴대폰과 노트북 브라우저를 준비하세요. 전용 브라우저 창을 자동으로 열려면 Wi-Fi를 시작하기 전에 [프록시 자동 검색](#전용-브라우저-자동-설정)을 켜세요. 사용 중인 브라우저에 바로 적용하려면 아래 PAC 설정을 따르세요. 두 방법 모두 휴대폰의 로컬 안내 페이지에서 시작하며 별도 계정이 필요 없습니다.

Git을 SSH로 쓰거나 UDP 또는 프록시를 무시하는 앱을 연결하려면 [전체 터널](#전체-터널)을 선택하세요. 노트북 관리자 권한이 필요합니다. 아래 웹 연결은 일반 권한으로도 작동합니다.

### 첫 연결

1. **공유를 시작하세요.** 휴대폰의 Wi-Fi와 모바일 데이터를 켜고 기본 핫스팟을 끄세요. 한국어로 바꾸려면 **Settings → Language → 한국어 → Save**를 선택하세요. **Wi-Fi 열기**를 누르고 안내를 읽은 뒤 **동의하고 시작**을 누르세요. Android 11·12에서는 위치 서비스를 켜고 Wi-Fi 설정을 위한 정확한 위치 권한을, Android 13 이상에서는 주변 기기 권한을 허용하세요.
2. **전용 Wi-Fi에 연결하세요.** 휴대폰에서 **보기**를 눌러 암호를 확인하고 표시된 네트워크에 노트북을 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요.
3. **노트북을 승인하세요.** 휴대폰의 **노트북 접속 주소**를 `http://`와 포트 번호까지 노트북 브라우저에 입력하세요. 안내 페이지에 표시된 노트북 IP와 휴대폰에 뜬 IP가 일치하면 **승인**을 누르세요. 공유를 시작할 때마다 신뢰하는 기기를 한 대씩 승인하세요.
4. **한 가지 방법을 선택하세요.** [Connect](#전용-브라우저-자동-설정)를 쓰려면 이 페이지에서 ZIP을 받으세요. PAC나 수동 설정을 쓰려면 노트북의 원래 설정을 기록해 두세요. 안내 페이지에서 `/proxy.pac`로 끝나는 PAC 주소를 복사해 아래 경로에 입력하세요. 수동 설정을 선택했다면 HTTPS 프록시 서버에 휴대폰의 IP와 포트를 입력하세요. 두 방법을 동시에 켜지 마세요.

| 운영체제 | PAC 주소를 입력할 위치 |
|---|---|
| macOS | 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → 자동 프록시 구성 |
| Windows | 설정 → 네트워크 및 인터넷 → 프록시 → 설정 스크립트 사용 |
| Linux(GNOME) | 네트워크 → 네트워크 프록시 → 자동 |

새 HTTPS 사이트를 열어 연결을 확인하세요. 기본 설정에서는 외부 사이트로 HTTPS 443번 포트만 중계합니다. 전용망의 안내 페이지는 HTTP로 열립니다. 외부 HTTP 80번 포트가 필요하면 **설정 → 프록시**에서 켜고 저장한 뒤 공유를 다시 시작하세요. 일반 HTTP는 요청과 응답 내용이 노출될 수 있습니다.

**사용을 마치면** 휴대폰에서 **공유 종료**를 누르고 노트북의 프록시 설정을 원래대로 복원하세요. 한 기기만 끊으려면 해당 IP 옆의 **차단**을 누르세요. 같은 IP가 다른 기기에 배정될 수 있으니 사용하지 않는 주소는 차단하세요.

### 전용 브라우저 자동 설정

**zRelay Connect**는 macOS, Windows, Linux에서 Chrome 또는 Edge 전용 창에 프록시를 설정합니다. Linux에서는 Chromium도 지원합니다. 임시 브라우저 프로필을 사용하고 시스템 프록시 설정은 유지합니다. PAC나 수동 설정을 사용했다면 원래 설정으로 복원한 뒤 전환하세요.

1. **자동 검색을 켜세요.** 휴대폰의 **설정 → 자동 연결**에서 **프록시 자동 검색**과 **연결 안내 자동 열기**를 켜고 저장하세요. 이미 공유 중이라면 다시 시작하세요. 자동 검색은 기본으로 꺼져 있습니다. 켜면 이 Wi-Fi에 연결된 기기가 승인 전에도 앱 설치별 공개 키를 요청할 수 있습니다.
2. **휴대폰에서 파일을 받으세요.** 전용 Wi-Fi에 연결한 뒤 폰에 표시된 `http://` 주소를 열고 노트북 IP를 확인해 승인하세요. **zRelay Connect 다운로드**에서 운영체제를 확인하고 [프로세서를 선택](PROXY-SETUP.ko.md#휴대폰에서-connect-받기)하세요. 인터넷 없이도 휴대폰에서 ZIP을 바로 받을 수 있습니다. 로컬 HTTP 다운로드는 암호화되지 않으므로 압축을 풀기 전에 폰의 **Connect 다운로드 검증**에서 해시를 확인하거나 별도로 신뢰할 수 있는 경로에서 [해당 릴리스](https://github.com/2lab-ai/zrelay/releases)의 SHA-256을 확인해 대조하세요.
3. **Connect를 실행하세요.** 계속 사용할 폴더에 압축을 풀고 그 폴더에서 터미널을 열어 아래 명령을 실행하세요. 노트북용 파일에는 Apple 공증과 Windows 게시자 서명이 없습니다. 실행이 차단되면 보안 설정을 유지하고 PAC를 사용하세요.
4. **처음 한 번 등록하세요.** 휴대폰에 표시된 12자리 코드를 입력하고 Enter를 누르세요. Connect는 휴대폰의 공개 키 지문을 저장하고 검색 응답의 서명을 확인합니다. Connect를 켜 두세요. 다음 공유부터는 같은 Wi-Fi에 연결한 뒤 두 화면의 IP가 일치하면 폰에서 **승인**을 누르세요.

| macOS 또는 Linux 터미널 | Windows PowerShell |
|---|---|
| `./zRelay-Connect -lang ko` | `.\zRelay-Connect.exe -lang ko` |

**안내 페이지가 안 열리면** 자동 연결의 두 항목을 확인하고 설정을 바꿨다면 공유를 다시 시작하세요. Connect에서 `r`과 Enter로 재시도하거나 전용 창에 폰이 표시한 주소를 입력하세요. Linux에서는 Chrome, Chromium 또는 Edge를 `/usr/bin`에서 실행할 수 있는지 확인하세요.

**Mac의 자동 프록시 인식**은 네트워크를 통해 설정 파일을 찾습니다. zRelay는 로컬 80번 포트를 쓸 수 있으면 `/wpad.dat`를 제공하지만 네트워크의 자동 검색 설정은 바꾸지 않습니다. Mac에서 파일을 찾지 못하면 [PAC 주소를 입력](PROXY-SETUP.ko.md#pac-주소로-연결하기)하거나 Connect를 사용하세요. 두 방법 모두 80번 포트 없이 작동합니다.

### 전체 터널

SSH 22번 포트로 Git을 쓰는 등 프록시 설정을 따르지 않는 앱을 연결할 때 사용하세요. 노트북의 경로와 DNS 설정이 바뀝니다. 이 모드는 전용 브라우저 창이 없어도 터미널에서 작동합니다.

**시작 전**에 다른 Connect 세션을 종료하고 기존 프록시 설정을 복원하세요. 자동 할당 여부를 포함해 현재 DNS 설정도 기록하세요. 휴대폰의 **Connect 다운로드 검증**에서 ZIP 해시를 대조한 뒤 신뢰할 수 있는 폴더에 압축을 푸세요. 네트워크 설정을 변경할 수 있는 노트북에서만 실행하세요. Connect는 자동으로 관리자 권한을 얻지 않습니다.

| 노트북 | 필요한 환경 | 압축을 푼 폴더에서 실행할 명령 |
|---|---|---|
| macOS | 관리자 권한과 기본 네트워크 도구 | `sudo ./zRelay-Connect -full -lang ko` |
| Linux | 루트 권한, `/dev/net/tun`, iproute2, systemd-resolved, `resolvectl` | `sudo ./zRelay-Connect -full -lang ko` |
| Windows | 관리자 PowerShell과 [Wintun](https://www.wintun.net/) | `.\zRelay-Connect.exe -full -lang ko` |

Windows에서는 Connect 실행 파일의 아키텍처에 맞고 WireGuard LLC가 서명한 공식 `wintun.dll`을 EXE와 같은 폴더에 두세요. ZIP에 이 DLL은 들어 있지 않습니다. 파일을 구할 수 없거나 실행이 차단되면 [웹 연결](#첫-연결)을 사용하세요.

1. **공유를 시작하세요.** 휴대폰의 **설정 → 프록시 → 전체 터널**을 켜고 저장하세요. 기본으로 꺼져 있으며 켜면 자동 검색과 HTTPS도 켜집니다. 이미 공유 중이라면 다시 시작하세요. 동의 안내를 확인하고 전용 Wi-Fi에 연결하세요.
2. **필요하면 Connect를 받으세요.** 노트북에 Connect가 없다면 폰의 안내 주소를 열고 같은 IP를 승인해 [ZIP을 받으세요](PROXY-SETUP.ko.md#휴대폰에서-connect-받기). 관리자 권한으로 실행하기 전에 파일을 검증하세요.
3. **터미널에서 등록하세요.** 위 명령을 실행해 네트워크 변경 사항을 확인한 뒤 `yes`를 입력하세요. 처음 등록할 때는 폰에 표시된 12자리 코드를 입력하세요. Connect는 휴대폰 공개 키 지문을 저장하고 검색 응답의 서명을 확인합니다. 관리자 계정과 일반 계정의 등록 기록은 다를 수 있습니다.
4. **노트북을 승인하세요.** 폰의 승인 요청에 나온 IP가 노트북의 로컬 IP와 같은지 확인하고 승인 대기 중이면 **승인**을 누르세요. 등록한 휴대폰에서도 공유 세션마다 IP 승인이 필요합니다. 승인된 기기 모두에 전체 터널이 허용되므로 목록을 확인하세요.
5. **연결을 확인하고 종료하세요.** 터미널을 열어 두고 공개 HTTPS 사이트와 평소 쓰는 Git 원격 저장소에 연결해 보세요. 끝나면 `q`를 입력하고 Enter를 누르거나 Ctrl+C를 누르세요. Connect가 경로와 DNS를 복원한 뒤 폰에서 공유를 종료하세요. 비정상 종료 후에는 경로와 DNS 설정을 확인하세요.

**Mac에서 강제 종료한 경우**에는 [시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → DNS](https://support.apple.com/ko-kr/guide/mac-help/mh14127/mac)를 확인하세요. Connect가 Wi-Fi 서비스의 DNS를 변경하므로 기존 서버와 달라졌다면 복원하세요. 원래 자동 할당을 썼다면 Connect가 추가한 수동 항목만 지우세요. Linux와 Windows에서는 임시 어댑터에 DNS를 적용합니다.

**DNS와 연결 범위.** Connect는 터널의 기본 DNS를 `1.1.1.1`로 설정합니다. 다른 서버를 쓰려면 실행 명령 끝에 `-dns`와 신뢰하는 DNS 서버의 공인 IPv4 주소를 차례로 붙이세요. 자체 DNS 설정을 쓰는 앱은 다른 서버를 선택할 수 있습니다. 공개 인터넷의 TCP·UDP 1~65535번 포트로 나가는 연결을 지원합니다. 사설망 접속과 외부에서 들어오는 포트 포워딩은 지원하지 않습니다. 실제 IPv4 핑 응답은 Android와 회선, 목적지의 정책에 따라 달라집니다. 핑이 실패해도 웹은 열릴 수 있습니다.

**보안.** 전용 Wi-Fi 구간에 VPN 암호화가 추가되지는 않습니다. 웹용 HTTP 스위치를 꺼도 이 모드에서는 TCP 80번 포트와 다른 평문 통신이 허용됩니다. 민감한 통신에는 HTTPS나 SSH를 사용하세요. 회선 정책, 다른 네트워크 경로, 드라이버와 기기 제한으로 연결이 실패할 수 있습니다. 백그라운드 앱도 모바일 데이터를 사용할 수 있습니다.

### 로그인할 때 자동 실행하기

**macOS와 Windows에서만 지원합니다.** 페어링한 뒤 **실행 중인 Connect 터미널**에 **`login on`**을 입력하고 Enter를 누르세요. `login status`로 확인하고 `login off`로 해제하세요. 세 명령 모두 현재 창을 유지하며, 터미널에서 일반 브라우저 모드로 직접 실행했을 때만 작동합니다.

다음 로그인부터 Connect가 등록한 휴대폰의 Wi-Fi를 기다렸다가 전용 브라우저를 엽니다. 실행 파일을 옮기지 마세요. 노트북에서 Wi-Fi 자동 연결도 켜 두면 편합니다. 공유를 다시 시작하면 IP를 새로 승인해야 합니다.

이미 로그인 시 자동으로 시작했다면 별도 터미널에서 [운영체제별 명령표](#start-at-login)를 사용하세요. `status`는 상태 확인, `reconnect`는 창 재연결, `stop`은 이번 로그인 동안 종료, `disable`은 종료와 자동 시작 해제입니다. **전용 창이 닫히기 전에 작업을 저장하세요.** 수동 실행이나 `-system`, `-restore`, `-forget`을 사용하려면 먼저 자동 실행 중인 Connect를 종료하세요.

### 암호와 화면 잠금

시작할 때 Wi-Fi Direct 응답을 최대 45초 기다립니다. Android가 이전 그룹 정보를 계속 반환하면 소유권과 저장된 이름·암호, 접속 기기 유무, 인터페이스 비활성 상태를 두 차례 확인합니다. 조건이 맞으면 공유를 다시 요청합니다. 시스템이 거절하면 잠시 후 다시 시도하세요.

화면 잠금 중 Android가 그룹 정보를 숨기더라도 기존 인터페이스와 주소, 서브넷, 프록시가 정상이고 소유권 변경이 감지되지 않으면 공유와 승인을 유지합니다. 재확인 중에는 기존 전송을 유지하고 새 연결과 승인만 보류합니다. 연결된 기기가 0대여도 정상입니다. 다른 네트워크로 바뀐 것이 확인되면 공유를 중단합니다.

Wi-Fi Direct 그룹이나 제어 채널이 끊기면 실행 중인 서비스가 저장된 이름과 암호로 복구를 시도합니다. **고정 Wi-Fi**와 **잠금 상태에서 공유 유지**를 사용하고, 폰의 Wi-Fi가 켜져 있어야 합니다. 공유를 시작한 뒤 설정을 바꿨거나 앱의 데이터 한도 또는 종료 시간을 지정했다면 다시 열지 않습니다. 재시도 간격은 1초, 3초, 8초이며 1분 이상 유지되면 다시 최대 세 번 시도할 수 있습니다. 그룹을 다시 열면 노트북에서 필요한 경우 Wi-Fi에 다시 연결하고 **휴대폰에서 IP를 다시 승인**하세요. 끊긴 다운로드는 다시 시작해야 할 수 있습니다. 공유 종료를 누르면 복구도 취소됩니다.

**설정 → 화면 잠금 → 연결 기록**에서 최근 10건의 시각, 화면과 절전 상태를 확인하고 복사·삭제할 수 있습니다. 암호, 네트워크 이름, IP, 방문 기록은 저장하지 않습니다. [갤럭시 절전 예외 설정](https://www.samsungsvc.co.kr/solution/1307505)을 확인하세요. 절전 옵션이 켜져 있다는 사실만으로 원인을 단정할 수 없습니다.

- **설정 → 전용 Wi-Fi**에서 **Android 임시 핫스팟 사용**을 꺼 두면 Wi-Fi Direct의 이름과 암호를 재사용합니다. 암호는 폰에 암호화해 저장됩니다. **새 암호 만들기 → 만들기 → 저장**을 누르면 다음 공유부터 바뀝니다. 임시 핫스팟은 매번 새 암호를 발급하며, 끄면 기존 정보로 돌아갑니다.
- **화면 잠금 → 잠금 상태에서 공유 유지**는 기본으로 켜져 있고 배터리를 더 씁니다. 끊긴다면 **배터리 설정 열기**에서 zRelay를 찾아 제한 없는 사용을 허용하세요. Android 절전 정책에 따라 통신이 제한될 수 있습니다.
- 최근 앱에서 닫아도 공유는 계속됩니다. 안드로이드가 앱을 종료해도 재부팅 전에는 복구될 수 있습니다. 저장된 Wi-Fi, 변경 없는 설정, 잠금 중 공유 유지가 필요하며 데이터 한도와 자동 종료는 꺼져 있어야 합니다. 복구 후 IP를 다시 승인하세요. 앱이나 알림의 **공유 종료**는 공유를 완전히 끝냅니다.
- **기기와 시간 → 미사용 시 승인 만료**를 0으로 두면 공유 중 승인이 유지됩니다. IP가 재할당될 수 있으니 쓰지 않는 주소는 차단하세요. 자동 종료와 데이터 한도는 별개입니다. 데이터 한도는 모든 기기의 송수신량 합계로 계산해 통신사 집계와 다를 수 있습니다.
- **프록시 → 동시 TCP 연결**은 모든 기기가 함께 쓰며 기본 128개, 조정 범위는 16~192개입니다. 한 브라우저도 여러 연결을 씁니다. 503이 뜨면 다른 전송이 끝난 뒤 재시도하세요. 웹 포트는 180초, SSH 22번을 포함한 나머지 TCP 포트는 2시간 동안 전송이 없으면 연결을 닫습니다. 기기 승인 만료 시간이 더 짧으면 그때 종료됩니다.
- UDP 응답이 6초간 없으면 Connect가 서명된 HTTP 응답을 확인합니다. 어댑터와 IP가 유지되면 마지막 확인 후 전용 창은 최대 90초, 시스템 프록시 모드는 약 12초 기다립니다. 어댑터나 IP가 바뀌면 더 일찍 종료될 수 있습니다.

**연결을 끊기 전에 저장하세요.** 수동 실행 중 `q`와 Enter로 종료합니다. 종료하거나 연결이 끊기면 전용 창이 닫히고 임시 프로필이 삭제됩니다.

### 승인했는데 사이트가 안 열릴 때

**승인**은 폰이 노트북에 사용을 허락했다는 뜻입니다. 프록시를 설정한 브라우저에서 새 HTTPS 사이트를 연 뒤 안내 페이지의 **이 노트북의 웹 연결**이나 폰의 IP별 수치를 확인하세요. **example.com 열기**를 누르면 외부로 연결해 데이터가 소모될 수 있습니다.

| 변화 | 확인할 내용 |
|---|---|
| 요청 수 그대로 | 캐시나 기존 터널을 쓰고 있을 수 있습니다. 프록시 설정을 확인하고 다른 사이트를 열어 보세요. Connect를 쓴다면 전용 창을 사용하세요. |
| DNS 또는 허용 주소 없음 | 도메인 조회에 실패했거나 허용된 공개 주소가 없습니다. 폰의 연결망과 VPN을 확인하세요. |
| TCP 연결 실패 | 폰에서 목적지에 연결하지 못했습니다. 폰 브라우저로 같은 사이트를 열어 보세요. |
| 연결 후 응답 없음 | 연결 후 아무 데이터도 받기 전에 닫혔습니다. |
| 응답 증가 | TLS 협상 메시지만 받은 상태일 수도 있습니다. 실제 페이지도 확인하세요. |

같은 IP의 다른 탭도 합산되며 방문 주소는 저장하지 않습니다. 차단하거나 공유를 종료하면 통계가 초기화됩니다. 승인된 노트북에서 안내 주소의 `/diagnostics`로 같은 정보를 볼 수 있습니다. 조회로 승인 기간이 늘어나지는 않습니다.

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
