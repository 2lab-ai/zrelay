Status: in-progress

# zRelay 1.0 shared Wi-Fi release

## User request verbatim

> /goal 이 기능 포함하여 1.0에 걸맞는 기능 포함하여 릴리즈 끝까지 진행해줘
> (1번으로 zrealy 폰 앱에서 qr을 출력하고 다른 폰에서 해당 qr만 읽어서 자동으로 연결되도록

## Fixed product intent

The sharing phone runs zRelay and displays a standard protected Wi-Fi QR. A second phone installs no zRelay package, scans the QR with the system camera and joins the zRelay Wi-Fi. The zRelay setup page then gives the shortest supported HTTP/HTTPS path and an explicit approval state.

## Platform contract

- A standard Android Wi-Fi QR can associate a phone with WPA Wi-Fi. It cannot write another phone's proxy settings or grant a VpnService from QR data. On first use set a manual proxy or PAC on the receiver when required. The setup page is optional. Joining, web approval and a successful web response are distinct states.
- Private Wi-Fi is the only path for another phone in this feature. Keep the phone's approval, quota, block and shutdown controls. System tethering is outside scope.
- zRelay private Wi-Fi remains protected. An open AP or silent proxy injection is outside the 1.0 contract.

## 1.0 acceptance

1. New/reset settings default to All apps. An explicit web-only choice is retained.
2. **Start sharing** handles an already-associated station by sending the user to system Wi-Fi settings when Android prevents ordinary-app disconnection, then resumes after the station is disconnected.
3. Active sharing offers a standard Wi-Fi QR with SSID and WPA password for another phone. Keep the phone public key fingerprint in the separate laptop QR when discovery is enabled. Never log or save QR text.
4. A second phone scans one QR and joins the zRelay private Wi-Fi without installing zRelay. The phone's local setup address is immediately available.
5. The flow for another phone gives proxy host, port and approval steps. Fresh settings enable HTTP on 80 and HTTPS via CONNECT on 443 after disclosure. Keep explicit opt-outs. An IP-only web approval must not allow arbitrary CONNECT, UDP, ping, full-device approval proofs or multiplexing. Revalidate the displayed identity atomically. Test with the production quota wrapper.
6. Mac Connect scans the Mac QR, confirms the SSID, sends the Mac key, waits for a matching phone approval, applies routes only after administrator approval, and shows actionable errors.
7. One-time approval is distinct from Remember this Mac. A six-digit code is optional, rotates every 30 seconds, is single-use, bounded and never a traffic grant.
8. A stale phone identity, denied approval, blocked IP, exhausted quota, missing discovery handler, Wi-Fi loss and route rollback each have distinct UI states.
9. Release artifacts, privacy text, bilingual docs, Homebrew formula, CI and PRD accounting describe the same behavior.

## Connection traces

- Other phone’s camera → WPA join → Wi-Fi proxy → public HTTP GET or HTTPS CONNECT → LocalProxy → SessionMeter → NetworkPolicy → pending request on the sharing phone. Allow web checks the displayed request and session. A maximum of four first GET, HEAD or HTTPS CONNECT requests may wait up to ten seconds. Approval lets the current request continue, subject to quota and public-address checks. The optional `/guest` page polls status and reply counts. A web grant in All apps mode returns `web`, which a tunnel client must reject.
- Desktop Connect with a manually pinned phone → register local IP → sign a challenge with a fresh process key on `/connect-approve` → compare the Connect device code and IP → Allow once → verify the signed grant → request administrator approval. Temporary identities cannot be remembered. Mac menu keys retain their separate approval and storage path. Web approval, refusal and stale identity cannot start an all-app tunnel.
- Explicit per-port laptop forwarding with discovery off → extended mode → owner confirmation for this laptop IP → permitted public destinations only. Keep the web approval separate. Blocking or ending a session closes live sockets and invalidates pending decisions.

## 1.0 exclusions

- Silent Android proxy configuration on a receiver that has no zRelay app.
- Full-device Internet over local-only Wi-Fi without either Connect/TUN or Android system tethering.
- Physical-device success claims from emulator evidence.
