Status: in-progress

# Pairing and Wi-Fi convergence

## Round 1 plan

1. Replace the primary 12-character prompt with signed Mac-key approval while preserving phone approval and IP checks.
2. Add an explicit six-digit rotating fallback only when Mac-key approval cannot proceed.
3. Make changed-phone recovery automatic, visible and safe.
4. Update English and Korean setup docs and the Mac UI.
5. Run Go race/vet, Java/Android policy checks and macOS self-test. Verify the observed Mac flow before release.

## Open work units

| ID | Status | Scope | Evidence |
|---|---|---|---|
| P1 | 🟡 | Mac primary flow and phone approval integration | `.prd/11-pairing-and-wifi.md` |
| P2 | 🚪 | Six-digit rotating fallback if Mac-key approval is unavailable | `.prd/11-pairing-and-wifi.md` |
| P3 | 🟡 | Android UI and signed discovery data | `.prd/11-pairing-and-wifi.md` |
| P4 | 🟡 | English/Korean docs and release checks | `.prd/11-pairing-and-wifi.md` |

## Open gaps

| ID | Status | Gap | Source |
|---|---|---|---|

## Build facts

- Local Go tests and vet pass after the changed-phone and Mac approval-first changes.
- macOS menu self-test passes with the current pairing UI.
- Android host gate passes Java, relay and policy suites with JDK 21. Its Darwin native C probe remains Linux-only and fails on macOS for `getrandom`, `GRND_NONBLOCK`, `SOCK_NONBLOCK` and `SOCK_CLOEXEC`.
- 2026-12-21: Java/Go approval interop passes for signed one-tap, pending, deny, stale session, IP-only rejection, remembered key, six-digit rotation, expiry, reuse and rate limiting.
- 2026-12-21: Mac QR Vision round-trips pass for six synthetic Android QR symbols. Physical camera and physical Wi-Fi handoff remain unexecuted.
