Status: in-progress

# Private previews 3 and 4 · continuity and updates

2026-12-18 · Supersedes earlier defaults. Keep this repository private under MIT.

| Request | Observable acceptance |
|---|---|
| T16 · Resume work on a paired laptop | Offer a per-user login option on macOS and Windows. Pair interactively first. Only a fresh response from the pinned phone may open the configured browser. Support inspection, manual stop and removal. Never make permanent proxy changes on login. |
| T17 · Keep sharing after lock | The foreground service stays active after screen off and removing the activity from Recents. Explicit Stop releases all resources. Only an eligible interrupted session can be restarted by Android. Device approvals never survive a service restart. |
| T18 · Avoid unexpected expiry | Idle approval timeout 0 disables expiry. Preserve configured positive values. Do not extend grants through status polling. Treat data and time limits separately. |
| T19 · Allow concurrent web traffic | No device quota. Exercise more than 48 concurrent authenticated tunnels. Keep setup reachable under load and limit socket and buffer use. Compare the forwarding path against preview 2. |
| T20 · Keep app data between versions | Check the signing identity and version, test a same-key installation over a prior build, and verify the app keeps the Wi-Fi and pairing identity. Prevent silent switching of the preview signing key. |
| T21 · Keep scope and claims accurate | Reconcile earlier PRDs and both manifesto assets with private access. Test the same sources as the APK. Keep the physical network check open until a real result is available. |

On the 2026-12-18 build host no physical Android handset is connected. An emulator can establish lifecycle and socket behavior. Only a handset and a real subscription can establish mobile throughput, background behavior on that manufacturer’s firmware and billing.

## Preview 4 · 2026-12-18

The owner authorized one dedicated permanent signing key in the private repository’s Actions secrets. The public certificate digest is pinned in the build script. A missing or different credential must stop a trusted release. No private key belongs in the source tree, test fixtures or distributed artifacts. [Verification and upgrade procedure](../docs/BUILD.md#signing).

## Preview 8 · Intermittent Wi-Fi loss

- T35. Keep an active tunnel when a single private address check fails. Block new access while verifying. Never keep approvals across actual network replacement. Stop for a different owner, changed address or disabled phone Wi-Fi.
- T36. Within an eligible user-started session, recover a confirmed lost group or control channel. Retain the credentials, start with no grants and bound the retries. Stop, an edited profile, a budget or a shutdown timer must not reactivate sharing.
- T37. Show recent interruptions and power state in Android settings. Never include passwords, Wi-Fi names, client addresses or browsing history. Diagnose separately from idle browser tunnel cleanup.

## Preview 9 · Stale Android group

- T38. On a slow Android 12 emulator we observed an inactive P2P interface and an old group snapshot after the 20-second startup deadline. A missing or down interface with zero clients is a candidate for recreation only after two checks one second apart with matching saved credentials, owner role and interface. Request creation without removing the cached group. An Android BUSY reply remains authoritative. Never assume that a cached group alone proves the phone is advertising.

## Preview 10 · Empty group reports on screen lock

- T39. On Android 12 an active group with the same interface and listener returned empty reports after screen off. Preview 9 incorrectly rebuilt it. Ignore repeated missing reports while the original interface index, name, address and prefix still match. A closed listener, confirmed loss of the interface or an explicit conflicting owner still takes precedence. Verify the same interface and grants after locking and unlocking.
