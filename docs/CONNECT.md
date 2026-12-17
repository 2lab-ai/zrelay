# zRelay Connect

[한국어 안내](#한국어)

Download the APK and Connect from [the same private release](https://github.com/2lab-ai/zrelay/releases) before switching networks. Sign in to GitHub with repository access. Use macOS arm64 for Apple silicon, macOS amd64 for Intel or Windows amd64 for Windows x64. The desktop binaries lack Apple notarization and a Windows publisher signature. Verify the release checksums or build from reviewed source. Sharing works without a GitHub login.

## Upgrading a preview

Save your work and stop sharing. Quit Connect. If you enabled login startup, use `-autostart disable` before replacing the helper. Re-enable it from the new folder after pairing.

Preview 4 starts a new, pinned signing identity. Upgrade in place from preview 4 onward. When moving from previews 1–3, record the existing Wi-Fi name and password privately before removing the old app. Verify the new file first. Reinstall once, then enter your previous Wi-Fi name and password in Settings → Private Wi-Fi before starting. **Uninstalling clears settings, saved Wi-Fi credentials and the phone’s pairing identity.** After a reinstall, run `./zRelay-Connect -forget` on macOS or `.\zRelay-Connect.exe -forget` in Windows PowerShell on each paired laptop. Run Connect again and verify the new code. Ordinary stops and starts retain the pairing.

## First connection

1. On your phone, turn on mobile data, Wi-Fi and Location. Turn off the built-in hotspot. Tap **Start Wi-Fi** in zRelay. Allow precise location on Android 11–12 or Nearby devices on Android 13+.
2. Extract the helper into a folder you intend to keep. Open a terminal in that folder. Run `./zRelay-Connect` on macOS or `.\zRelay-Connect.exe` in PowerShell. Keep this terminal open during manual use.
3. Join the displayed network from the laptop’s Wi-Fi menu. Tap **Show** on the phone for the password. Stay connected if the laptop reports no internet.
4. Enter the phone’s separate **12-character pairing code** in the terminal once. Connect verifies a signed reply and remembers the full public-key fingerprint.
5. By default the setup page opens in a dedicated Chrome or Edge window. Match the laptop IP and tap **Allow** on the phone. Browse in that window. Approve the IP again for each new sharing session.

## Start at login

After successful pairing, run one of these from the extracted folder. Add `-lang ko` to the enable command for Korean. Startup is optional, applies only to your user account and takes effect at the next computer login. Keep the executable at this path. The helper runs in browser mode and leaves system proxy settings alone.

| Action | macOS Terminal | Windows PowerShell |
|---|---|---|
| Start at next login | `./zRelay-Connect -autostart enable` | `.\zRelay-Connect.exe -autostart enable` |
| Check status | `./zRelay-Connect -autostart status` | `.\zRelay-Connect.exe -autostart status` |
| Reopen the window on discovery | `./zRelay-Connect -autostart reconnect` | `.\zRelay-Connect.exe -autostart reconnect` |
| Stop for this login | `./zRelay-Connect -autostart stop` | `.\zRelay-Connect.exe -autostart stop` |
| Stop and remove login startup | `./zRelay-Connect -autostart disable` | `.\zRelay-Connect.exe -autostart disable` |

Connect waits for your laptop to join the paired phone’s Wi-Fi. You can enable automatic joining in the laptop’s own Wi-Fi settings. A new phone session always needs your approval. macOS uses a per-user LaunchAgent. Windows uses a Startup shortcut created with PowerShell and Windows Script Host.

**Save your work before stopping, reconnecting or disabling.** These actions close the temporary browser window. Stop the login helper before launching a manual copy or using `-system`, `-restore` or `-forget`.

## Saved Wi-Fi

Wi-Fi Direct reuses the same network name and password on this installation. The phone encrypts the password with an Android Keystore key. Under **Settings → Private Wi-Fi**, leave the password blank to keep the saved credentials. Choose **New password → Generate → Save** to change it next session.

For a custom name enter 1–32 printable ASCII characters and a password of 8–63 printable ASCII characters. Names without `DIRECT-` followed by two letters or digits get a `DIRECT-zR-` prefix and may be shortened to 32 characters. Join the name shown on the sharing screen.

If Wi-Fi Direct is unavailable, enable **Use temporary Android hotspot**, save and start again. Android chooses a temporary name and password each session. Turn the option off to return to the saved network.

## Screen lock and recovery

- **Settings → Screen lock → Keep sharing when locked** is on by default. It keeps the CPU awake during sharing and uses extra battery. If locking interrupts traffic, open **Battery settings**, select zRelay and allow unrestricted use if available. Android may still limit background traffic.
- Swiping the app out of Recents leaves sharing active. End it with **Stop sharing** in the app or notification. If Android kills the process, it may restart a user-started session during the same boot. This requires saved Wi-Fi, unchanged settings, **Keep sharing when locked** on, no data budget and no stop timer. Approve each IP again after recovery. An explicit stop ends sharing.
- In **Devices and timers**, set the idle approval timeout to 0 to keep approvals active for that session. New installations default to 0. Existing saved values may still expire idle approvals. Revoke unused IPs, especially on a network where addresses can be reassigned. Also check the stop timer and shared data limit.
- The **Proxy** setting for simultaneous TCP connections applies across all devices. The default is 128, adjustable from 16 to 192. Each browser may use many connections. Higher limits can increase resource use. An idle TCP tunnel closes after 180 seconds even if the device remains approved. If the proxy reports 503 at capacity, retry after other transfers finish.
- After six seconds without UDP replies, Connect requests a signed HTTP response from the same phone. On an unchanged local adapter and address, the dedicated window waits up to 90 seconds after the last valid proof. Optional `-system` mode waits about 12 seconds before attempting to restore proxy settings. Losing the adapter or local address can end either session immediately. These checks cannot restore mobile coverage.

**Save your work before disconnecting.** In manual mode, press `q` then Enter to quit. On exit or disconnect, Connect closes the dedicated window and removes its temporary profile. Other browser profiles stay intact.

## Web traffic

Preview 5 reports local Wi-Fi approval separately from web traffic. Update the phone over the official preview 4. Keep Connect, launch sharing again, approve the laptop, and reload the phone’s local page. You can also read the totals on the phone under the laptop address.

1. Note the counts, open a new HTTPS website in the affected browser, then return to the setup page. **Open example.com** starts one external visit in a new tab when you choose it. Mobile data charges may apply.
2. A flat Requests count means no new allowed forwarding request reached the proxy. Try a fresh site to avoid a cached result or a reused tunnel. Compare the same URL in the dedicated Connect window.
3. DNS means lookup failed. Address means there were no permitted public endpoints. TCP fail means the phone could not open a connection. No reply means bytes went out but none came back before close. A Reply may be only a TLS message, not a completed page.
4. Other tabs can contribute. The counters are per approved IP and contain no destination names. Revoking approval or ending sharing clears them. An approved client can read the same text at `/diagnostics` on the phone's setup origin. Polling never grants or renews access.

The Android app shows the active route, including a VPN when Android reports it. It follows the default network. A data connection available to the phone browser may differ from the one available to zRelay. DNS results are filtered individually, with IPv4 and IPv6 attempts interleaved. A translated address must pass the active link's NAT64 /96 and embedded IPv4 checks. No traffic is retried after a tunnel starts.

## Test with the screen locked

Pair once, leave discovery on and join the phone’s Wi-Fi. You can keep Connect running and use a second terminal. Diagnostics open no browser and leave proxy settings untouched.

| Test | macOS | Windows PowerShell |
|---|---|---|
| Local Wi-Fi only | `./zRelay-Connect -check 2m` | `.\zRelay-Connect.exe -check 2m` |
| Add one internet download | `./zRelay-Connect -check 2m -check-url https://example.com/file.bin` | `.\zRelay-Connect.exe -check 2m -check-url https://example.com/file.bin` |

**Local test.** Lock the phone when prompted. Every three seconds, Connect checks signed UDP and HTTP replies from the paired phone. The summary shows successes, misses and mean round-trip time per protocol. Misses indicate gaps in local replies. A clean result alone cannot confirm internet access. Choose a duration from `5s` to `60m`.

**Optional download.** Approve the laptop on the phone and enable HTTPS first. Replace the example with a direct public HTTPS file URL without credentials, port, query or fragment. Redirects are refused. The download begins once the phone is verified, so lock it **before** running this command to sample speed while locked. The Mbit/s result covers one transfer through the phone’s proxy. **Data charges may apply** for up to 8 MiB of content plus overhead.

## Manual options

- Use `-lang ko` for Korean on the laptop. On the phone choose **Settings → Language → 한국어 → Save**.
- Use `-host 192.168.42.17` if broadcast or DHCP discovery fails. Substitute the IP on your phone. Connect still verifies the signed response.
- Enter `r` and press Enter to reopen the window or retry a failed launch.
- `-system` asks for confirmation before changing proxy settings for the macOS Wi-Fi service named Wi-Fi or the current Windows user. The helper refuses conflicting proxy settings and attempts to disable its entries on exit. A disabled server address may remain visible on macOS. After a crash, exit other copies and run `-restore`. Check proxy settings before switching networks.
- Without Connect, open the displayed URL on the laptop to request approval. Enter the PAC URL in automatic proxy configuration or set HTTP and HTTPS proxies manually. Restore earlier settings after use.

## 한국어

기존 핫스팟을 끄기 전에 저장소 접근 권한이 있는 GitHub 계정으로 로그인해 [같은 릴리즈](https://github.com/2lab-ai/zrelay/releases)에서 APK와 노트북용 Connect를 받으세요. 애플 실리콘 맥은 macOS arm64, 인텔 맥은 macOS amd64, 윈도우 x64는 Windows amd64를 선택하세요. 데스크톱 프리뷰에는 Apple 공증과 Windows 게시자 서명이 없습니다. 다운로드 후 체크섬을 확인하세요. 공유 중에는 GitHub 로그인이 필요 없습니다.

### 이전 버전에서 업데이트

작업을 저장하고 공유를 종료하세요. 로그인 자동 시작을 등록했다면 기존 폴더에서 `-autostart disable`로 해제한 뒤 새 파일로 교체하세요. 일반 실행 중에는 `q`와 Enter로 종료하세요.

프리뷰 4부터 고정 서명으로 배포합니다. 이후 같은 서명의 상위 버전은 기존 앱 위에 설치하세요. 프리뷰 1~3을 쓰던 분은 먼저 Wi-Fi 이름과 암호를 안전하게 기록한 뒤 파일 출처를 확인하고 기존 앱을 삭제하세요. 새 앱에서 설정 → 전용 Wi-Fi에 같은 값을 저장하면 기존 Wi-Fi 정보를 재사용할 수 있습니다. **삭제하면 설정과 Wi-Fi 암호, 연결 코드가 초기화됩니다.** 이때 각 노트북에서 맥은 `./zRelay-Connect -forget`, 윈도우는 `.\zRelay-Connect.exe -forget`을 한 번 실행하고 새 코드로 다시 등록하세요.

### 첫 연결

1. 휴대폰에서 모바일 데이터, Wi-Fi, 위치를 켜고 기본 핫스팟은 끄세요. zRelay에서 **Settings → Language → 한국어 → Save**를 선택한 뒤 **Wi-Fi 열기**를 누르세요. Android 11·12는 정확한 위치, 13 이상은 주변 기기 권한을 허용하세요.
2. Connect를 계속 보관할 폴더에 압축을 푸세요. 그 폴더에서 맥은 터미널로 `./zRelay-Connect -lang ko`, 윈도우는 PowerShell로 `.\zRelay-Connect.exe -lang ko`를 실행하세요. 수동 실행 중에는 터미널을 열어 두세요.
3. 휴대폰에서 **보기**로 암호를 확인하고 노트북의 Wi-Fi 메뉴에서 표시된 이름에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요.
4. 처음 한 번 터미널에 휴대폰의 12자리 연결 코드를 입력하세요. 전용 Chrome 또는 Edge 창이 열리면 IP를 비교해 폰에서 **승인**하세요. 그 창에서 웹을 사용하세요. 공유를 새로 시작할 때마다 IP를 다시 승인해야 합니다.

### 로그인할 때 자동 실행하기

최초 연결을 마치면 맥은 `./zRelay-Connect -autostart enable -lang ko`, 윈도우는 `.\zRelay-Connect.exe -autostart enable -lang ko`를 실행하세요. 다음 로그인부터 현재 사용자 계정에서만 Connect가 시작됩니다. 실행 파일을 옮기지 마세요. 자주 쓰는 Wi-Fi는 노트북 설정에서 자동 연결을 켤 수 있습니다. Connect는 연결된 네트워크에서 등록한 휴대폰을 찾고 전용 브라우저를 엽니다.

[운영체제별 명령표](#start-at-login)에서 `status`는 상태 확인, `reconnect`는 전용 창을 닫은 뒤 다시 연결, `stop`은 이번 로그인 동안 종료, `disable`은 종료와 자동 시작 등록 해제입니다. **창이 닫히기 전에 작업을 저장하세요.** 수동 실행이나 `-system`, `-restore`, `-forget`을 쓰려면 먼저 자동 실행 중인 Connect를 종료하세요.

### 암호와 화면 잠금

- **설정 → 전용 Wi-Fi**에서 **Android 임시 핫스팟 사용**을 꺼 두면 Wi-Fi Direct로 같은 이름과 암호를 계속 사용합니다. 암호는 폰에 암호화해 저장됩니다. **새 암호 만들기 → 만들기 → 저장**을 누르면 다음 공유부터 변경됩니다. 임시 핫스팟을 켜면 매번 임시 암호가 발급되고 기존 정보는 보존됩니다.
- **설정 → 화면 잠금 → 잠금 상태에서 공유 유지**는 기본으로 켜져 있습니다. 공유 중 배터리를 더 사용합니다. 그래도 끊기면 **배터리 설정 열기**에서 zRelay를 찾아 ‘제한 없음’ 또는 ‘최적화 안 함’을 선택하세요. Android 절전 정책에 따라 통신이 제한될 수 있습니다.
- 최근 앱 화면에서 zRelay를 밀어 닫아도 공유는 계속됩니다. 종료하려면 앱이나 알림의 **공유 종료**를 누르세요. 사용자가 저장된 Wi-Fi로 시작한 뒤 설정을 바꾸지 않았고 잠금 중 공유가 켜져 있으며 데이터 한도와 종료 타이머가 모두 꺼져 있다면 Android가 프로세스 종료 후 공유를 복구할 수 있습니다. 재부팅 후에는 직접 시작해야 합니다. 이때 IP를 다시 승인해야 합니다.
- **기기와 시간**에서 미사용 시 승인 만료를 0으로 두면 세션을 끝낼 때까지 승인이 유지됩니다. 새 설치의 기본값은 0입니다. 예전 설정이 남았다면 값을 확인하세요. IP는 다른 기기에 재할당될 수 있으니 쓰지 않는 IP는 차단하세요. 공유 자동 종료와 데이터 한도도 확인하세요.
- **프록시**의 동시 TCP 연결 수는 모든 기기가 함께 씁니다. 기본값은 128개이며 16~192개로 조정할 수 있습니다. 브라우저 하나도 여러 연결을 씁니다. 큰 값을 설정하면 메모리 사용량이 늘어날 수 있습니다. 기기 승인을 유지해도 180초 동안 통신이 없는 TCP 터널은 닫힙니다. 연결이 가득 차서 503 응답이 오면 다른 전송이 끝난 후 다시 시도하세요.
- Connect는 UDP 응답이 6초간 없으면 휴대폰에 서명된 응답을 HTTP로 요청합니다. 같은 어댑터와 IP가 유지되면 전용 브라우저는 마지막 유효 응답부터 약 90초, 시스템 프록시 모드는 약 12초까지 기다립니다. 어댑터나 IP가 바뀌면 더 일찍 종료될 수 있습니다.

### 승인했는데 사이트가 안 열릴 때

프리뷰 4를 사용 중이면 APK만 덮어 설치하세요. 기존 Connect를 그대로 쓸 수 있습니다. 공유를 시작하고 노트북을 승인한 뒤 휴대폰 주소로 들어가 새로고침하세요. ‘이 노트북의 웹 연결’에서 수치를 확인하고, 같은 브라우저에서 새 사이트를 연 뒤 수치가 어떻게 바뀌는지 확인하세요. ‘example.com 열기’는 직접 누를 때만 외부 사이트를 엽니다.

| 확인한 변화 | 의미와 다음 조치 |
|---|---|
| 요청 수 그대로 | 새 프록시 요청이 관측되지 않았습니다. 캐시와 기존 연결의 영향을 줄이기 위해 처음 여는 사이트로 시험하세요. Connect 전용 창에서도 같은 주소를 확인하세요. |
| DNS 또는 허용 주소 없음 | 폰에서 이름을 조회하지 못했거나 연결 가능한 공개 주소가 없습니다. 앱 상단의 휴대전화 연결망을 확인하세요. |
| TCP 연결 실패 | 휴대전화에서 목적지에 새 연결을 열지 못했습니다. 휴대전화 브라우저에서 같은 사이트를 비교하세요. |
| 연결 후 응답 없음 | 연결 후 데이터를 보냈으나 응답을 받기 전에 닫혔습니다. |
| 응답 증가 | 목적지에서 일부 데이터가 돌아왔습니다. TLS 협상 중 메시지만 도착했을 수도 있습니다. |

다른 탭에서 연 연결도 합산됩니다. 통계는 승인한 IP별로 집계하며 방문 주소를 저장하지 않습니다. 기기 차단 또는 공유 종료 시 초기화됩니다.

### 화면 잠금 진단

최초 페어링을 마치고 자동 탐색을 켠 상태에서 휴대폰의 Wi-Fi에 연결하세요. Connect 실행 중에도 새 터미널에서 진단할 수 있습니다. 진단은 브라우저를 열거나 프록시 설정을 바꾸지 않습니다.

| 진단 | 맥 | 윈도우 PowerShell |
|---|---|---|
| 로컬 Wi-Fi만 확인 | `./zRelay-Connect -check 2m -lang ko` | `.\zRelay-Connect.exe -check 2m -lang ko` |
| 인터넷 속도도 한 번 측정 | `./zRelay-Connect -check 2m -check-url https://example.com/file.bin -lang ko` | `.\zRelay-Connect.exe -check 2m -check-url https://example.com/file.bin -lang ko` |

**로컬 확인.** 안내가 나오면 휴대폰을 잠그세요. 3초마다 등록한 휴대폰의 서명된 UDP·HTTP 응답을 확인하고 방식별 성공 횟수, 실패 횟수, 평균 왕복 시간을 표시합니다. 실패는 로컬 응답을 받지 못했다는 뜻입니다. 모두 성공해도 인터넷 연결까지 보장되지는 않습니다. 검사 시간은 `5s`부터 `60m`까지 지정할 수 있습니다.

**인터넷 속도 측정.** 휴대폰에서 노트북을 승인하고 HTTPS를 켜세요. 예시 주소는 계정 정보, 포트 번호, 쿼리, 프래그먼트가 없는 공개 HTTPS 파일 주소로 바꾸세요. 리디렉션은 허용하지 않습니다. 등록한 휴대폰을 확인하는 즉시 다운로드하므로 잠금 중 속도를 보려면 **실행 전에 화면을 잠그세요.** 휴대폰 프록시를 거친 한 번의 전송 속도를 Mbit/s로 표시합니다. **본문 최대 8 MiB와 추가 통신량에 데이터 요금이 발생할 수 있습니다.**

### 직접 연결하거나 설정 복구하기

- 자동 탐색에 실패하면 `-host` 뒤에 폰에 표시된 IP를 넣어 실행하세요. 수동 실행 중에는 `r`과 Enter로 창을 다시 열 수 있습니다.
- 로그인 자동 실행은 시스템 프록시를 변경하지 않습니다. 수동 실행 시 `-system`을 지정하고 확인해야 적용됩니다. 기존 프록시 설정과 충돌하면 적용하지 않습니다. 비정상 종료 후에는 다른 Connect를 종료하고 `-restore`로 복구한 뒤 시스템 프록시를 확인하세요.
- Connect 없이 사용할 때는 노트북에서 폰에 표시된 주소를 열고 승인을 요청하세요. PAC 주소 또는 HTTP·HTTPS 프록시를 직접 설정하고 종료할 때 기존 값으로 되돌리세요.
