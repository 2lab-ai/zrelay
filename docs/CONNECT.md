# zRelay Connect

Run the helper on the laptop you want to connect. Download it from [the zRelay releases](https://github.com/2lab-ai/zrelay/releases). macOS uses the arm64 archive on Apple silicon or amd64 on Intel. Windows x64 uses the windows-amd64 archive. These preview binaries have no Apple notarization or Microsoft publisher signature. Verify the checksum or build from the source you reviewed. No login item or background service is installed.

1. Start the phone hotspot with **Start Wi-Fi** in zRelay. Join the displayed Wi-Fi from the laptop. Keep the connection if the laptop reports no internet.
2. Extract the archive. In Terminal on Mac run `./zRelay-Connect` in the extracted folder. In PowerShell run `.\zRelay-Connect.exe`. Leave it running while you work. You can also launch the helper before joining.
3. On the first connection enter the **12-character pairing code** shown on the phone into that terminal. The Wi-Fi password is separate. Connect checks signed replies and remembers the full public-key fingerprint. When the phone changes or you reinstall it, run the helper with `-forget` and verify the new code.
4. The setup page opens in a dedicated Chrome or Edge window. Match the IP on the phone, tap **Approve**, and open websites in the same window. Only apps using the proxy get web access. When you rejoin, the helper recognizes a new session and opens the page once if enabled on the phone.
5. **Save your work before disconnecting.** Exit with `q` and Enter. The helper closes its temporary window and removes the temporary profile. A sustained loss of phone replies (about 12 seconds) also triggers cleanup. Normal browser windows keep their own settings.

## Options

- `-lang ko` uses Korean on the laptop. The phone has **Settings → Language → 한국어 → Save**.
- `-host 192.168.42.17` selects the phone address manually if broadcast or DHCP discovery fails. Substitute the IP on your own phone. It still verifies the signed response.
- Enter `r` and press Enter to reopen the dedicated window or retry a failed launch.
- `-system` asks for confirmation before changing proxy settings for the macOS Wi-Fi service named Wi-Fi or the current Windows user. This is optional. The helper refuses conflicting proxy settings and attempts to disable its entries on exit. A disabled server address may remain visible on macOS. After a crash, exit other copies and run `-restore`. Verify your proxy settings before switching to another network.
- Without the helper, open the displayed URL on the laptop to request approval, then enter the displayed PAC URL in automatic proxy configuration or set both HTTP and HTTPS proxies manually. Restore earlier settings after use. A browser alone does not configure an unmanaged OS.

## 한국어

1. 휴대폰에서 zRelay를 열고 **Settings → Language → 한국어 → Save**를 선택한다. **Wi-Fi 열기**를 누르고 노트북에서 표시된 네트워크에 접속한다. ‘인터넷 없음’ 표시가 떠도 연결을 유지한다.
2. 압축을 푼 폴더에서 맥은 터미널로 `./zRelay-Connect -lang ko`, 윈도우는 PowerShell로 `.\zRelay-Connect.exe -lang ko`를 실행한다. 사용 중에는 이 창을 열어 둔다.
3. 처음 한 번 휴대폰의 12자리 연결 코드를 입력한다. 전용 Chrome 또는 Edge 창이 열리면 IP를 비교해 폰에서 **승인**한다. 그 창에서 웹을 사용한다. 도우미가 켜져 있으면 다음 연결부터 휴대폰을 인식해 페이지를 연다.
4. **먼저 작업을 저장한다.** 연결이 약 12초간 끊기거나 도우미에서 q와 Enter를 누르면 전용 창이 닫히고 임시 프로필이 삭제된다. 자동 탐색에 실패하면 `-host` 뒤에 폰에 표시된 IP를 입력한다. 앱 재설치로 연결 코드가 바뀌면 `-forget`으로 기존 등록을 해제한다.
