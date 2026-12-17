Status: in-progress

# Connect and private preview

2026-12-18 · [Preview 3](04-continuity.md) extends these requirements. Repository access remains private under the MIT license.

When a laptop joins the phone's network, a running helper identifies the phone and opens the local approval page in a proxied browser. A person verifies the phone once and approves each address on the phone for each new session. No app-imposed device limit. AP hardware, address space and concurrent connection resources still apply.

| Request | Evidence required |
|---|---|
| T4 · Automatic proxy | A signed, fresh local discovery reply starts an isolated browser. System mode needs explicit consent and rollback. A PAC URL remains available. |
| T5 · Open on connection | Display the page once per session. Clear the session on sustained loss. An unrelated peer cannot trigger the browser once paired. |
| T6 · Settings | Validate persisted options, with optional session traffic allowance and custom network credentials on supported Android versions. |
| T7 · Release | Verify a downloadable APK plus macOS and Windows helpers in a GitHub preview. |
| T8 · Alternatives | Compare with upstream project documentation and make the case for scoped sharing without overstating results. |
| T9 · Rights, language and speed | English first, Korean option, bilingual user-rights manifesto. Check performance through actual local transfers with correctness checks. |
| T10 · MIT | Keep the MIT grant. T14 supersedes the original public visibility request. |
| T11 · No device quota | Approve over twelve clients in a test subnet. Keep individual revocation, optional idle expiry and overload protection. |

The helper is necessary for automatic browser control. A phone alone cannot start a remote program on an unmanaged laptop. The product does not certify a carrier's accounting, and the manifesto advocates a standard of conduct without claiming a legal exemption.

## Screen off and repeat connections

- T12 · The foreground service should keep relaying with the screen off. Request a bounded partial wake lock while sharing, release it on shutdown and show the system battery settings without silently changing them. Signed checks should tolerate a temporary interruption in discovery.
- T13 · On Android 11+ with Wi-Fi Direct, keep the same network name and encrypted password across sessions. Support deliberate rotation. Report an error if stored credentials cannot be read or the saved network cannot start. Use a temporary Android hotspot only when explicitly selected. Preserve the saved credentials in that mode.
- T14 · Verify private visibility on GitHub. Keep release files in the same private repository. Runtime proxy traffic must work independently of a GitHub account.
- T15 · After six seconds without signed UDP replies, try a signed HTTP challenge for the same paired session on the same local link. No HTTP pairing or activation. Close the isolated window after 90 seconds without proof and restore optional system mode after 12 seconds. End either session earlier on loss of its local interface or address.

## Preview 3 handoff

[04-continuity](04-continuity.md) defines the current login, recovery, capacity and update criteria. Login startup is opt-in after pairing. The phone starts with a disabled idle approval timer on a new installation. Existing positive settings remain effective. The TCP forwarding limit applies across all devices and defaults to 128 connections, adjustable from 16 to 192. Stop and recovery both require fresh approvals at the next start. Earlier preview measurements describe the builds named in the test record.
