Status: in-progress

# Laptop setup and optional zRelay Connect

A laptop can use the local setup page and configure the PAC URL or the HTTPS proxy manually. Connect is optional. To open a dedicated browser automatically, enable discovery on the phone, accept the disclosure, run Connect on the laptop and verify the phone's pairing code. Pairing identifies the phone. The phone owner approves each laptop IP for the session.

## Pairing transition

The current release still uses the 12-character signed-phone prefix as an explicit first-pair confirmation. The in-progress pairing contract moves the primary flow to Mac-key approval on the phone. Connect will keep the encrypted Wi-Fi association, remove manual Wi-Fi password entry from the Connect UI and use a six-digit rotating code only as an explicit fallback. A literal open Wi-Fi network requires authenticated transport encryption and is outside this document's current implementation.

| Requirement | Acceptance |
|---|---|
| T4 · Automatic proxy | An interactive session uses the signed All apps choice to request temporary routing after IP approval. Otherwise the default is an isolated browser. System mode requires explicit consent, a conflict check and rollback. |
| T5 · Setup page | When enabled, open the page once per session. An unrelated peer cannot activate a paired browser. |
| T6 · Settings | Validate and persist the network profile, protocol choices, time limit and data budget. Keep discovery and public HTTP forwarding off by default. |
| T7 · Release | Create a GitHub Release on an explicit release request, such as a version tag. Check the APK, both macOS architectures, the Windows archive and their checksums. |
| T8 · Alternatives | Document when a scoped browser proxy fits the task. Ground comparisons in published project documentation. |
| T9 · Language and performance | Default to English, offer Korean, and include the bilingual manifesto. Verify transferred payloads in performance tests. |
| T10 · License | Include the MIT license. |
| T11 · Client isolation | Approve more than twelve addresses on a test subnet. Verify independent revocation, optional idle expiry and overload protection. |
| T12 · Screen lock | Keep the foreground service active while sharing. Bound the partial wake lock and release it at shutdown. Offer a link to system battery settings. |
| T13 · Wi-Fi identity | Reuse the saved Wi-Fi Direct name and encrypted password until the owner changes them. Report unreadable credentials. Use a temporary hotspot only on request and preserve the saved profile. |
| T14 · Access | Runtime sharing must work without a GitHub account. |
| T15 · Session checks | After six seconds without signed UDP replies, try a signed HTTP challenge for the same paired session and local link. HTTP challenges cannot pair a phone or start a session. |

## Disconnection

Close the isolated window after 90 seconds without signed proof. In system mode restore the proxy after 12 seconds without proof. In All apps mode, check the signed phone and approval every three seconds and remove temporary routes and DNS on disconnect. End any session immediately if its local interface or address disappears. See [session continuity](04-continuity.md) for recovery and login behavior.
