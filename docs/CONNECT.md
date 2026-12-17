# zRelay Connect

[한국어 안내](#한국어)

Sign in to GitHub with access to this private repository. Download the APK and matching helper from [the same preview release](https://github.com/2lab-ai/zrelay/releases) before disconnecting your current hotspot. Choose macOS arm64 on Apple silicon, macOS amd64 on Intel or Windows amd64 on Windows x64. These helpers have no Apple notarization or Microsoft publisher signature. Verify checksums or build from reviewed source. No GitHub login is needed to use the proxy.

## Upgrading a preview

A new temporary APK signing key prevents an in-place update. Save your work first. Uninstalling the old APK clears its settings, Wi-Fi credentials and pairing identity. Install the new APK, quit the old Connect helper and extract the new one. On each paired laptop run `./zRelay-Connect -forget` on macOS or `.\zRelay-Connect.exe -forget` in Windows PowerShell. Then start Connect normally and verify the new code. Ordinary stops and starts keep your pairing.

## First connection

1. Turn on mobile data, Wi-Fi and Location on your phone. Turn off the built-in hotspot. In zRelay, tap **Start Wi-Fi**. Allow precise location on Android 11–12 or Nearby devices on Android 13+.
2. Extract Connect. In that folder run `./zRelay-Connect` in macOS Terminal or `.\zRelay-Connect.exe` in PowerShell. Keep it running. It does not install a background service.
3. Join the displayed network from the laptop’s regular Wi-Fi menu. Tap **Show** on the phone to see the password. Keep the connection even if the laptop reports no internet.
4. Enter the phone’s **12-character pairing code** in the terminal once. Connect checks a signed reply and remembers the full public-key fingerprint.
5. The setup page opens in a dedicated Chrome or Edge window. Match the laptop IP and tap **Allow** on the phone. Browse in that window. Connect recognizes the phone when you rejoin. Each new sharing session needs approval on the phone. Idle approvals expire after 15 minutes by default.

## Saved Wi-Fi

Wi-Fi Direct reuses the first network name and password on this installation. The phone encrypts the password with an Android Keystore key. In **Settings → Private Wi-Fi**, leave the password blank to keep the existing credentials. To rotate it, choose **New password → Generate → Save**. Changes apply next session.

For a custom name enter 1–32 printable ASCII characters and a password of 8–63 printable ASCII characters. Names without `DIRECT-` followed by two letters or digits get a `DIRECT-zR-` prefix and may be shortened to 32 characters. Join the name shown on the sharing screen.

If Wi-Fi Direct is unavailable, enable **Use temporary Android hotspot**, save and start again. Android supplies a temporary name and password each session. Turn the option off to return to the saved network.

## Screen lock and recovery

**Settings → Screen lock → Keep sharing when locked** is on by default. It keeps the CPU awake during sharing and uses more battery. If locking still interrupts traffic, tap **Battery settings**, select zRelay and allow unrestricted use if available. Android may still limit background traffic. Check the stop timer, idle timeout and session limit as well.

Connect tries a signed local HTTP check after six seconds without UDP replies. This can keep an existing session open while discovery is interrupted. It cannot restore mobile coverage. With the same local adapter and address, the dedicated window waits up to 90 seconds without a valid reply. Optional `-system` mode waits about 12 seconds before attempting to restore proxy settings. Losing that adapter or address can end either session immediately.

**Save your work before disconnecting.** Press `q` then Enter to quit. On exit or disconnect, Connect closes its dedicated window and removes its temporary profile. Other browser profiles stay intact.

## Options

- `-lang ko` uses Korean on the laptop. The phone has **Settings → Language → 한국어 → Save**.
- `-host 192.168.42.17` selects the phone address manually if broadcast or DHCP discovery fails. Substitute the IP on your own phone. It still verifies the signed response.
- Enter `r` and press Enter to reopen the dedicated window or retry a failed launch.
- `-system` asks for confirmation before changing proxy settings for the macOS Wi-Fi service named Wi-Fi or the current Windows user. This is optional. The helper refuses conflicting proxy settings and attempts to disable its entries on exit. A disabled server address may remain visible on macOS. After a crash, exit other copies and run `-restore`. Verify your proxy settings before switching to another network.
- Without the helper, open the displayed URL on the laptop to request approval, then enter the displayed PAC URL in automatic proxy configuration or set both HTTP and HTTPS proxies manually. Restore earlier settings after use. A browser alone does not configure an unmanaged OS.

## 한국어

기존 핫스팟을 끄기 전에 저장소 접근 권한이 있는 GitHub 계정으로 로그인해 [같은 릴리즈](https://github.com/2lab-ai/zrelay/releases)에서 APK와 노트북용 Connect를 받으세요. 애플 실리콘 맥은 macOS arm64, 인텔 맥은 macOS amd64, 윈도우 x64는 Windows amd64를 선택하세요. 설치 후 웹을 사용할 때는 GitHub 로그인이 필요 없습니다.

**이전 프리뷰를 쓰던 경우** 임시 서명이 달라지면 기존 APK를 삭제한 뒤 새로 설치해야 합니다. 이때 설정과 Wi-Fi 암호, 연결 코드가 초기화됩니다. 기존 Connect를 종료하고 새 버전 폴더에서 맥은 `./zRelay-Connect -forget`, 윈도우는 `.\zRelay-Connect.exe -forget`을 한 번 실행한 뒤 아래 순서로 다시 등록하세요.

1. 휴대폰에서 모바일 데이터, Wi-Fi, 위치를 켜고 기본 핫스팟은 끄세요. zRelay에서 **Settings → Language → 한국어 → Save**를 선택한 뒤 **Wi-Fi 열기**를 누르세요. Android 11·12는 정확한 위치, 13 이상은 주변 기기 권한을 허용하세요.
2. 압축을 푼 폴더에서 맥은 터미널로 `./zRelay-Connect -lang ko`, 윈도우는 PowerShell로 `.\zRelay-Connect.exe -lang ko`를 실행하세요. 사용 중에는 이 창을 열어 두세요.
3. 휴대폰에서 **보기**로 암호를 확인하고 노트북의 일반 Wi-Fi 메뉴에서 표시된 이름에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요.
4. 처음 한 번 터미널에 휴대폰의 12자리 연결 코드를 입력하세요. 전용 Chrome 또는 Edge 창이 열리면 IP를 비교해 폰에서 **승인**하세요. 그 창에서 웹을 사용하세요. 공유를 새로 시작할 때마다 IP를 다시 승인해야 합니다.
5. **종료 전에 작업을 저장하세요.** 연결이 끊기거나 터미널에서 `q`와 Enter를 누르면 전용 창이 닫히고 임시 프로필이 삭제됩니다. 자동 탐색에 실패하면 `-host` 뒤에 폰에 표시된 IP를 넣어 다시 실행하세요.

### 암호와 화면 잠금

- **설정 → 전용 Wi-Fi**에서 **Android 임시 핫스팟 사용**을 꺼 두면 Wi-Fi Direct로 같은 이름과 암호를 계속 사용합니다. 암호는 폰에 암호화해 저장됩니다. **새 암호 만들기 → 만들기 → 저장**을 누르면 다음 공유부터 변경됩니다. Wi-Fi Direct가 지원되지 않아 임시 핫스팟을 켜면 매번 임시 암호가 발급되며 기존 정보는 보존됩니다.
- **설정 → 화면 잠금 → 잠금 상태에서 공유 유지**는 기본으로 켜져 있습니다. 공유 중 배터리를 더 사용합니다. 그래도 끊기면 **배터리 설정 열기**에서 zRelay를 찾아 ‘제한 없음’ 또는 ‘최적화 안 함’을 선택하세요. 공유 자동 종료와 미사용 시 승인 만료 시간도 확인하세요.
- Connect는 UDP 응답이 6초간 없으면 휴대폰에 서명된 응답을 HTTP로 요청합니다. 같은 어댑터와 IP가 유지되면 전용 브라우저는 마지막 유효 응답부터 약 90초, 시스템 프록시 모드(`-system`)는 약 12초까지 기다립니다. 어댑터나 IP가 바뀌면 더 일찍 종료될 수 있습니다.
