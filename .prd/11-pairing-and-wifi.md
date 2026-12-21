Status: in-progress

# Phone approval first connection

## User intent

The user wants a Mac app to reach the phone with one clear approval action on the phone. The user does not want to type a Wi-Fi password and then type a second desktop pairing password before approving the Mac. A short rotating code is acceptable only when the app cannot safely identify the phone and the user chooses the fallback.

## Current state

- [LIVE] Android creates an encrypted Wi-Fi Direct or temporary hotspot profile. The Mac must associate with that network before local discovery can run. macOS cannot join a WPA network without credentials or an OS-level credential exchange.
- [LIVE] Connect stores the phone public-key fingerprint in `phone.sha256` and currently asks for a 12-character prefix before saving it.
- [LIVE] The phone already exposes signed discovery, IP approval and a Mac-key trust flow. Normal Connect uses signed phone identity and IP approval. The Mac-key trust flow is used by the automatic Wi-Fi login path.
- [LIVE] The current local Mac process is `0.3.3`. After a phone uninstall and reinstall, its signing key changes. The Mac correctly rejected the new key, but the UI did not automatically enter a replacement flow.

## Contract

### Primary flow

1. Use an existing network or scan the phone's local Wi-Fi QR with the Mac camera to join without typing credentials. Never open an unprotected relay. Do not silently move a Mac to a new Wi-Fi network.
2. Connect discovers a signed phone and generates or loads the Mac P-256 identity.
3. Connect sends the Mac-key challenge to the phone. The phone shows the Mac identity and the user taps **Allow** or **Remember and allow**.
4. Connect accepts the session only after the phone's signed response and the phone-side approval both succeed. The Mac stores the phone fingerprint after the approved session.
5. A changed identity starts recovery automatically. Preserve the Mac key and the last working phone record until a fresh approved session actually reaches helper readiness. Ignore unrelated responses during a healthy connection. A pending, denied, malformed or interrupted attempt cannot save a phone. A successful repeat connection must work with the existing file. A one-time grant does not remember the Mac on Android.

### Fallback code

When the user chooses **Use short code**, the phone displays a six-digit code that changes every 30 seconds. Connect accepts the current time window and one adjacent window, never persists the code, limits failed attempts and clears it after a successful selection. The code selects the intended signed phone; Mac-key approval still authorizes the tunnel. Unsupported older phone builds show an update error before consuming the code.

### Wi-Fi credential boundary

The product removes manual Wi-Fi password entry from the Mac app. It keeps WPA-protected Wi-Fi credentials under the phone's control. A literal passwordless open access point is out of this contract because the current local HTTP and relay paths are not link-encrypted. An open AP requires a separate authenticated and encrypted transport design before it is safe to ship.

## Acceptance scenarios

1. Start the phone and join a previously saved zRelay Wi-Fi profile. Open Connect. The Mac app shows one approval state and does not ask for a Wi-Fi password or a 12-character pairing code.
2. Approve the displayed Mac key on the phone. Connect reaches All apps or browser mode and reports the approved session.
3. Uninstall and reinstall zRelay on the phone. The next discovery shows `Phone identity changed` and a clear action to approve the new Mac. The Mac does not remain in an endless reconnect loop.
4. Enter a six-digit fallback code from the phone. A code from the prior 30-second window may work once. A code older than the accepted window, malformed input or repeated failures is rejected with a clear reason.
5. A different nearby phone cannot activate the Mac without its own phone-side approval. A stale saved fingerprint never grants access to a new identity.
6. Existing encrypted Wi-Fi profiles, IP approval, Mac-key trust, route rollback and release compatibility remain intact.

## Non-goals

- Making a WPA Wi-Fi network joinable without any credential exchange.
- Shipping an open access point before the relay and setup paths have authenticated encryption.
- Treating a six-digit code as the sole security boundary.

## Current implementation in this round

- [TARGET→IMPLEMENTED] Interactive Mac All apps discovery no longer asks for the static 12-character phone code. It sends the generated Mac P-256 key to the phone's existing MacTrust challenge and waits for phone approval before starting the tunnel.
- [TARGET→IMPLEMENTED] A changed phone identity clears the stale fingerprint, reports the reason in the menu, and returns to signed discovery. The old manual/browser path remains available for compatibility.
- [TARGET→IMPLEMENTED] The six-digit rotating fallback changes every 30 seconds, accepts only the current/previous open-dialog window, is single-use and rate-limited. It selects a phone and never authorizes traffic by itself.
- [TARGET→IMPLEMENTED] Connect documentation now says it does not ask for a Wi-Fi password. The WPA-protected Wi-Fi profile remains required for initial association and is kept outside the Connect input flow.
