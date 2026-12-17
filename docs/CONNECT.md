# zRelay Connect

[한국어 안내](#한국어) · [First connection](#first-connection) · [Start at login](#start-at-login) · [Screen lock test](#test-with-the-screen-locked)

Get the Android APK and one laptop ZIP from [the private release](https://github.com/2lab-ai/zrelay/releases) **before switching Wi-Fi**. Choose macOS arm64 for Apple silicon, macOS amd64 for Intel or Windows amd64 for Windows x64. Desktop previews lack Apple notarization and a Windows publisher signature. [Verify the files](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing). GitHub access is only needed for the download.

## Upgrading a preview

**From previews 4–9**, save your work and stop sharing. Install the signed preview 10 APK over the existing app to keep your settings, saved Wi-Fi and pairing. Start sharing and approve the laptop again. The old Connect still works for browsing. Connect from preview 6 already supports `login` shortcuts and `-check-web`. Kernel relay only requires updating the phone.

To replace Connect, save your tabs. Quit a manual session with `q` and Enter. If you enabled startup, run the old helper with [`-autostart disable`](#start-at-login) first. Extract the new ZIP to a permanent folder, run Connect and use `login on` if you want startup again. Keep the existing pairing.

**From previews 1–3**, the signing key changed. Save your Wi-Fi name and password privately before uninstalling. This clears settings and the phone’s pairing identity. Install the new APK, enter the saved values under **Settings → Private Wi-Fi** and save. On each laptop, run `./zRelay-Connect -forget` on Mac or `.\zRelay-Connect.exe -forget` in PowerShell once, then pair again.

## First connection

1. **Phone.** Install zRelay on Android 11+. Enable mobile data, Wi-Fi and Location. Turn off the built-in hotspot. Tap **Start Wi-Fi**. Allow precise location on Android 11–12 or Nearby devices on 13+.
2. **Laptop.** Join the Wi-Fi shown on the phone. Tap **Show** for its password. Stay connected even if the laptop reports “No internet.” Extract Connect, open a terminal in its folder and run the command for your system below.
3. **Pair once.** Enter the separate 12-character code from the phone in the Connect terminal and press Enter. Connect stores the phone’s public-key fingerprint.
4. **Approve each session.** Match the IP in the new Chrome or Edge window with the request on the phone. Tap **Allow**. Browse in that window and leave Connect running. Repeat on each laptop. **Block** disconnects only the selected IP.

| macOS Terminal | Windows PowerShell |
|---|---|
| `./zRelay-Connect` | `.\zRelay-Connect.exe` |

**If the setup page stays closed**, check **Settings → Automatic setup** on the phone. Enable both switches, save and restart sharing. Press `r` then Enter in Connect to retry, or open the address shown on the phone in the dedicated window.

## Start at login

After pairing, type **`login on`** and press Enter **inside the running Connect terminal**. Use `login status` to check or `login off` to remove startup. These commands keep your current session open. They work in manual browser mode only.

At your next computer login, Connect waits for the paired phone’s Wi-Fi and opens the dedicated browser automatically. Keep the executable in place. Enable auto-join in laptop Wi-Fi settings if desired. You still approve each new sharing session on the phone.

For a helper already running at login, use a separate terminal in the Connect folder. These commands also work with preview 5. Append `-lang ko` to the enable command for Korean.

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

During startup zRelay waits up to 45 seconds for Wi-Fi Direct. If the framework reports an old group with no clients, the app checks for the same owner, saved name and password and two inactive interface readings before asking Android to create the group again. A busy radio can still decline.

Android can return an empty Wi-Fi Direct report when the phone locks. Preview 10 keeps sharing as long as the same kernel interface, private address, subnet and listener are active and there is no contradictory ownership report. A brief lookup failure pauses new requests and approvals while existing transfers continue. An idle group with no clients is valid. A confirmed change of network identity stops sharing.

If Android drops the group or its control channel, the running service can reopen **saved Wi-Fi** with the same name and password. Keep **Keep sharing when locked** on. Automatic recovery requires unchanged settings, phone Wi-Fi on, no session data budget and no stop timer. There are up to three retries with 1, 3 and 8 second delays. Allow another set after a minute of stable sharing. If the group is rebuilt, reconnect the laptop if necessary and **approve its IP again**. Active downloads may need restarting. Stop cancels pending recovery.

**Settings → Screen lock → Connection history** keeps the last ten events on this phone with the screen and power state. Copy or clear them there. No passwords, Wi-Fi names, laptop addresses or browsing history are recorded. A power setting by itself cannot establish the cause. [Android Low Power Standby](https://developer.android.com/reference/android/os/PowerManager#isLowPowerStandbyEnabled()) can restrict the network of a running foreground service.

- **Settings → Screen lock → Keep sharing when locked** is on by default and uses extra battery. If traffic stops, open **Battery settings** and allow unrestricted use for zRelay if available. Android may still limit background activity.
- Closing the app from Recents keeps sharing active. If Android terminates it, recovery on the same boot requires saved Wi-Fi, unchanged settings, screen-off sharing enabled, no data limit and no stop timer. Approve each IP again after recovery. **Stop sharing** in the app or notification ends the session.
- Under **Devices and timers**, set **Idle timeout** to 0 to keep approvals for the session. Revoke unused addresses because IPs can be reassigned. Check the stop timer and data limit separately. The data limit counts relayed uploads and downloads across all devices. Your carrier’s figures may differ.
- Under **Proxy**, the default is 128 concurrent TCP connections across devices, adjustable from 16 to 192. One browser can use many connections. Retry a 503 after other transfers finish. Idle TCP tunnels close after 180 seconds independently of approval.
- Connect tries signed HTTP checks after six seconds without UDP replies. On an unchanged link it waits up to 90 seconds after the last verified reply in browser mode or about 12 seconds in system mode. Losing the adapter or address can end the session sooner.

**Save before disconnecting.** Press `q` then Enter to quit a manual session. Exiting or disconnecting closes the dedicated window and removes its temporary profile.

## Web traffic

**Approved** means the phone granted access. Open a fresh HTTPS site in the Connect window, then return to **This laptop’s web traffic**. You can also check the IP’s counters on the phone. **Open example.com** makes an external request and may use mobile data.

| What changed | What to check |
|---|---|
| Requests stayed flat | Try a new site to avoid the cache or a reused tunnel. Make sure you’re using the dedicated window. |
| DNS or Address | Lookup failed or no permitted public address remained. Check the active phone network, including VPN. |
| TCP fail | The phone could not connect. Try the same site in the phone browser. |
| No reply | The connection closed before any bytes came back. |
| Reply increased | Some bytes came back, possibly only a TLS message. Check the page itself. |

Counters include other tabs on that IP and omit destination names. Revocation or stopping sharing clears them. Approved laptops can read `/diagnostics` at the local setup address. Polling does not renew approval.

## Test with the screen locked

Pair once, join the phone’s Wi-Fi and leave automatic setup on. Run **one** command in a second terminal in the Connect folder. The test leaves your browser and proxy settings alone. For internet checks, enable HTTPS and approve the laptop before locking the phone. **Mobile data charges may apply.**

| Test | macOS | Windows PowerShell |
|---|---|---|
| Local link only | `./zRelay-Connect -check 2m` | `.\zRelay-Connect.exe -check 2m` |
| Local link and web | `./zRelay-Connect -check 30m -check-web https://example.com/` | `.\zRelay-Connect.exe -check 30m -check-web https://example.com/` |
| One speed sample | `./zRelay-Connect -check 2m -check-url https://example.com/file.bin` | `.\zRelay-Connect.exe -check 2m -check-url https://example.com/file.bin` |

- **Local link.** Lock the phone when prompted. Every three seconds Connect checks signed UDP and HTTP replies for the requested duration (`5s`–`60m`). A local success alone says nothing about the internet.
- **Web.** With `-check 30m`, Connect sends a fresh HTTPS HEAD request through the proxy at **0, 2 and 30 minutes**. The first is a baseline. Lock the phone and compare later results. At two minutes or less it checks only the start and end. Each check requires the same verified phone, session and link. The last can take 15 extra seconds. No page body is requested.
- **Results.** A skipped sample means the local verification failed. `CONNECT 403` calls for checking approval, HTTPS and quota. For `CONNECT 502`, see [Web traffic](#web-traffic). After `CONNECT 200`, check TLS and the site’s HTTP code. Even `HTTP 405` shows the server responded, though it may reject HEAD. These samples cannot establish uninterrupted connectivity.
- **Speed.** Replace the file example with a real public HTTPS file. Lock the phone **before** running the command. It downloads once, up to 8 MiB of content plus overhead. Use either `-check-url` or `-check-web`. Both require a public HTTPS URL without credentials, port, query or fragment and do not follow redirects.

## Manual options

- For Korean, choose **Settings → Language → 한국어 → Save** and use `-lang ko` on the laptop.
- If discovery fails, pass `-host` followed by the phone’s displayed private IPv4 address. Connect still checks the signature.
- `-system` asks before changing the macOS Wi-Fi proxy or Windows user proxy. Conflicting settings prevent activation. After a crash, exit other copies, run `-restore` and check the settings.
- Without Connect, open the displayed local URL and approve the laptop on the phone. Choose either the PAC URL or manual HTTP and HTTPS proxies using the displayed host and port. Preserve and restore previous settings after use.

## 한국어

[첫 연결](#첫-연결) · [로그인 자동 실행](#로그인할-때-자동-실행하기) · [화면 잠금 진단](#화면-잠금-진단)

**Wi-Fi를 바꾸기 전에** [비공개 릴리즈](https://github.com/2lab-ai/zrelay/releases)에서 안드로이드 APK와 노트북용 ZIP을 받으세요. 애플 실리콘 맥은 macOS arm64, 인텔 맥은 macOS amd64, 윈도우 x64는 Windows amd64입니다. 노트북용 프리뷰에는 Apple 공증과 Windows 게시자 서명이 없습니다. [다운로드 검증 방법](https://github.com/2lab-ai/zrelay/blob/main/docs/BUILD.md#signing)을 확인하세요. GitHub 로그인은 다운로드할 때만 필요합니다.

### 이전 버전에서 업데이트

**프리뷰 4~9**에서 작업을 저장하고 공유를 종료한 뒤 기존 앱 위에 서명된 프리뷰 10 APK를 설치하세요. 설정과 저장된 Wi-Fi, 페어링 정보가 유지됩니다. 공유를 다시 열고 노트북을 승인하세요. 기존 Connect로도 웹을 쓸 수 있습니다. 프리뷰 6의 Connect는 이미 `login`과 `-check-web`을 지원합니다. 커널 중계는 폰만 업데이트하면 됩니다.

교체 전 작업을 저장하세요. 수동으로 실행했다면 `q`와 Enter로 종료하고, 자동 시작을 등록했다면 기존 폴더에서 [`-autostart disable`](#start-at-login)을 실행하세요. 새 ZIP을 계속 쓸 폴더에 풀고 Connect를 실행하세요. 다시 자동 시작하려면 `login on`을 입력하세요. 기존 페어링은 그대로 두세요.

**프리뷰 1~3**은 서명이 달라 한 번만 재설치해야 합니다. 삭제하면 설정과 연결 코드가 초기화되니 먼저 Wi-Fi 이름과 암호를 안전하게 기록하세요. 새 앱의 **설정 → 전용 Wi-Fi**에 기존 값을 저장하세요. 페어링한 각 노트북에서 맥은 `./zRelay-Connect -forget`, 윈도우는 `.\zRelay-Connect.exe -forget`을 한 번 실행한 뒤 새 코드로 등록하세요.

### 첫 연결

1. **휴대폰.** 안드로이드 11 이상에서 zRelay를 설치하세요. 모바일 데이터, Wi-Fi, 위치를 켜고 기본 핫스팟은 끄세요. **Settings → Language → 한국어 → Save**를 선택하고 **Wi-Fi 열기**를 누르세요. 안드로이드 11·12는 정확한 위치, 13 이상은 주변 기기 권한을 허용하세요.
2. **노트북.** 폰의 **보기**로 Wi-Fi 암호를 확인하고 표시된 네트워크에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요. Connect 압축을 푼 폴더에서 아래 명령을 실행하세요.
3. **최초 등록.** 폰에 별도로 표시되는 12자리 코드를 Connect 터미널에 입력하고 Enter를 누르세요. 노트북이 휴대폰의 공개 키 지문을 기억합니다.
4. **공유할 때마다 승인.** 새로 열린 Chrome 또는 Edge 창의 IP와 폰에 뜬 IP가 같으면 **승인**하세요. Connect를 켜 둔 채 그 창에서 웹을 사용하세요. 다른 노트북도 각각 승인하고, 사용을 끝낸 기기만 **차단**할 수 있습니다.

| 맥 터미널 | 윈도우 PowerShell |
|---|---|
| `./zRelay-Connect -lang ko` | `.\zRelay-Connect.exe -lang ko` |

**안내 페이지가 안 열리면** 폰의 **설정 → 자동 연결**에서 두 항목을 모두 켜고 저장한 뒤 공유를 다시 열어 보세요. Connect에서 `r`과 Enter로 재시도하거나 전용 창에 폰이 표시한 주소를 입력하세요.

### 로그인할 때 자동 실행하기

페어링한 뒤 **실행 중인 Connect 터미널**에 **`login on`**을 입력하고 Enter를 누르세요. `login status`로 확인하고 `login off`로 해제하세요. 세 명령 모두 현재 창을 유지하며, 터미널에서 일반 브라우저 모드로 직접 실행했을 때만 작동합니다.

다음 로그인부터 Connect가 등록한 휴대폰의 Wi-Fi를 기다렸다가 전용 브라우저를 엽니다. 실행 파일을 옮기지 마세요. 노트북에서 Wi-Fi 자동 연결도 켜 두면 편합니다. 공유를 다시 시작하면 IP를 새로 승인해야 합니다.

이미 로그인 시 자동으로 시작했다면 별도 터미널에서 [운영체제별 명령표](#start-at-login)를 사용하세요. 프리뷰 5에서도 쓸 수 있습니다. `status`는 상태 확인, `reconnect`는 창 재연결, `stop`은 이번 로그인 동안 종료, `disable`은 종료와 자동 시작 해제입니다. **전용 창이 닫히기 전에 작업을 저장하세요.** 수동 실행이나 `-system`, `-restore`, `-forget`을 사용하려면 먼저 자동 실행 중인 Connect를 종료하세요.

### 암호와 화면 잠금

시작할 때 Wi-Fi Direct 응답을 최대 45초 기다립니다. Android가 이전 그룹 정보를 계속 반환하면 소유권과 저장된 이름·암호, 접속 기기 유무, 인터페이스 비활성 상태를 두 차례 확인합니다. 조건이 맞으면 공유를 다시 요청합니다. 시스템이 거절하면 잠시 후 다시 시도하세요.

화면 잠금 중 Android가 그룹 정보를 숨기더라도 기존 인터페이스와 주소, 서브넷, 프록시가 정상이고 소유권 변경이 감지되지 않으면 공유와 승인을 유지합니다. 프리뷰 10은 전용 주소를 한 번 확인하지 못해도 공유를 종료하지 않습니다. 재확인 중에는 기존 전송을 유지하고 새 연결과 승인만 보류합니다. 연결된 기기가 0대여도 정상입니다. 다른 네트워크로 바뀐 것이 확인되면 공유를 중단합니다.

Wi-Fi Direct 그룹이나 제어 채널이 끊기면 실행 중인 서비스가 저장된 이름과 암호로 복구를 시도합니다. **고정 Wi-Fi**와 **잠금 상태에서 공유 유지**를 사용하고, 폰의 Wi-Fi가 켜져 있어야 합니다. 공유를 시작한 뒤 설정을 바꿨거나 앱의 데이터 한도 또는 종료 시간을 지정했다면 다시 열지 않습니다. 재시도 간격은 1초, 3초, 8초이며 1분 이상 유지되면 다시 최대 세 번 시도할 수 있습니다. 그룹을 다시 열면 노트북에서 필요한 경우 Wi-Fi에 다시 연결하고 **휴대폰에서 IP를 다시 승인**하세요. 끊긴 다운로드는 다시 시작해야 할 수 있습니다. 공유 종료를 누르면 복구도 취소됩니다.

**설정 → 화면 잠금 → 연결 기록**에서 최근 10건의 시각, 화면과 절전 상태를 확인하고 복사·삭제할 수 있습니다. 암호, 네트워크 이름, IP, 방문 기록은 저장하지 않습니다. [갤럭시 절전 예외 설정](https://www.samsungsvc.co.kr/solution/1307505)을 확인하세요. 절전 옵션이 켜져 있다는 사실만으로 원인을 단정할 수 없습니다.

- **설정 → 전용 Wi-Fi**에서 **Android 임시 핫스팟 사용**을 꺼 두면 Wi-Fi Direct의 이름과 암호를 재사용합니다. 암호는 폰에 암호화해 저장됩니다. **새 암호 만들기 → 만들기 → 저장**을 누르면 다음 공유부터 바뀝니다. 임시 핫스팟은 매번 새 암호를 발급하며, 끄면 기존 정보로 돌아갑니다.
- **화면 잠금 → 잠금 상태에서 공유 유지**는 기본으로 켜져 있고 배터리를 더 씁니다. 끊긴다면 **배터리 설정 열기**에서 zRelay를 찾아 제한 없는 사용을 허용하세요. Android 절전 정책에 따라 통신이 제한될 수 있습니다.
- 최근 앱에서 닫아도 공유는 계속됩니다. 안드로이드가 앱을 종료해도 재부팅 전에는 복구될 수 있습니다. 저장된 Wi-Fi, 변경 없는 설정, 잠금 중 공유 유지가 필요하며 데이터 한도와 자동 종료는 꺼져 있어야 합니다. 복구 후 IP를 다시 승인하세요. 앱이나 알림의 **공유 종료**는 공유를 완전히 끝냅니다.
- **기기와 시간 → 미사용 시 승인 만료**를 0으로 두면 공유 중 승인이 유지됩니다. IP가 재할당될 수 있으니 쓰지 않는 주소는 차단하세요. 자동 종료와 데이터 한도는 별개입니다. 데이터 한도는 모든 기기의 송수신량 합계로 계산해 통신사 집계와 다를 수 있습니다.
- **프록시 → 동시 TCP 연결**은 모든 기기가 함께 쓰며 기본 128개, 조정 범위는 16~192개입니다. 한 브라우저도 여러 연결을 씁니다. 503이 뜨면 다른 전송이 끝난 뒤 재시도하세요. 180초간 쓰지 않은 터널은 승인 상태와 별도로 닫힙니다.
- UDP 응답이 6초간 없으면 Connect가 서명된 HTTP 응답을 확인합니다. 어댑터와 IP가 유지되면 마지막 확인 후 전용 창은 최대 90초, 시스템 프록시 모드는 약 12초 기다립니다. 어댑터나 IP가 바뀌면 더 일찍 종료될 수 있습니다.

**연결을 끊기 전에 저장하세요.** 수동 실행 중 `q`와 Enter로 종료합니다. 종료하거나 연결이 끊기면 전용 창이 닫히고 임시 프로필이 삭제됩니다.

### 승인했는데 사이트가 안 열릴 때

**승인**은 폰이 노트북에 사용을 허락했다는 뜻입니다. 전용 창에서 새 HTTPS 사이트를 연 뒤 안내 페이지의 **이 노트북의 웹 연결**이나 폰의 IP별 수치를 확인하세요. **example.com 열기**를 누르면 외부로 연결해 데이터가 소모될 수 있습니다.

| 변화 | 확인할 내용 |
|---|---|
| 요청 수 그대로 | 캐시나 기존 터널을 쓰고 있을 수 있습니다. 전용 창에서 다른 사이트를 열어 보세요. |
| DNS 또는 허용 주소 없음 | 도메인 조회에 실패했거나 허용된 공개 주소가 없습니다. 폰의 연결망과 VPN을 확인하세요. |
| TCP 연결 실패 | 폰에서 목적지에 연결하지 못했습니다. 폰 브라우저로 같은 사이트를 열어 보세요. |
| 연결 후 응답 없음 | 연결 후 아무 데이터도 받기 전에 닫혔습니다. |
| 응답 증가 | TLS 협상 메시지만 받은 상태일 수도 있습니다. 실제 페이지도 확인하세요. |

같은 IP의 다른 탭도 합산되며 방문 주소는 저장하지 않습니다. 차단하거나 공유를 종료하면 통계가 초기화됩니다. 승인된 노트북에서 안내 주소의 `/diagnostics`로 같은 정보를 볼 수 있습니다. 조회로 승인 기간이 늘어나지는 않습니다.

### 화면 잠금 진단

최초 등록을 마치고 자동 연결을 켠 뒤 폰의 Wi-Fi에 연결하세요. Connect 폴더에서 별도 터미널을 열어 아래 중 **한 가지**를 실행하세요. 브라우저나 프록시 설정은 바뀌지 않습니다. 인터넷 확인은 HTTPS를 켜고 노트북을 승인한 뒤에 사용하세요. **모바일 데이터 요금이 발생할 수 있습니다.**

| 진단 | 맥 | 윈도우 PowerShell |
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
- Connect 없이 쓰려면 노트북에서 폰이 표시한 주소를 열고 휴대폰에서 승인하세요. PAC 주소를 사용하거나 표시된 주소와 포트로 HTTP·HTTPS 프록시를 직접 설정하세요. 기존 설정을 기록해 두고 사용 후 복원하세요.
