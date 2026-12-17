Status: in-progress

# Connect and public preview

2026-12-17 · Extends 01 and 02. Supersedes the two-address limit, manual-only setup and Korean default.

When a laptop joins the phone's network, a running helper identifies the phone and opens the local approval page in a proxied browser. A person verifies the phone once and approves each address on the phone for each new session. No app-imposed device limit. AP hardware, address space and concurrent connection resources still apply.

| Request | Evidence required |
|---|---|
| T4 · Automatic proxy | A signed, fresh local discovery reply starts an isolated browser. System mode needs explicit consent and rollback. A PAC URL remains available. |
| T5 · Open on connection | Display the page once per session. Clear the session on sustained loss. An unrelated peer cannot trigger the browser once paired. |
| T6 · Settings | Validate persisted options, with optional session traffic allowance and custom network credentials on supported Android versions. |
| T7 · Release | Verify a downloadable APK plus macOS and Windows helpers in a GitHub preview. |
| T8 · Alternatives | Compare with upstream project documentation and make the case for scoped sharing without overstating results. |
| T9 · Rights, language and speed | English first, Korean option, bilingual user-rights manifesto. Check performance through actual local transfers with correctness checks. |
| T10 · Public MIT | Verify source visibility and include the MIT grant. |
| T11 · No device quota | Approve over twelve clients in a test subnet. Keep individual revocation, session expiry and overload protection. |

The helper is necessary for automatic browser control. A phone alone cannot start a remote program on an unmanaged laptop. The product does not certify a carrier's accounting, and the manifesto advocates a standard of conduct without claiming a legal exemption.
