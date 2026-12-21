# pairing — done (append-only)

## R1 — closed 2026-12-21

- measured P5✅ P6✅ G1✅ G2✅ G3✅ · result: Mac key approval, QR join and rotating code tests passed; physical camera and physical Wi-Fi remained unexecuted · closed rows: P5, P6, G1, G2, G3 · commit/PR: pending

### Closed rows

| ID | Source | Universe Item | Observable Acceptance | AS-IS Evidence | Status | Gap | Dispatch | Verification Evidence | Last Measured |
|---|---|---|---|---|---|---|---|---|---|
| P5 | feat/approval-first | Mac signed approval | approval, deny, stale session and reconnect are distinct | desktop/mac_menu.go | ✅ | none in virtual/integration test | mac_engine | go test -race, JavaApproval | 2026-12-21 |
| P6 | feat/approval-first | QR and six-digit fallback | protected QR parses and code rotates/consumes | ui/macos/WiFiJoin.swift, ApprovalCode.java | ✅ | physical camera not run | mac_join, android_start | 176 Mac renders, Vision 6/6, ApprovalCodeTest | 2026-12-21 |
| G1 | compatibility:manual-path | manual clients | Windows/Linux/terminal retain manual pairing | desktop/main.go | ✅ | none | pairing_guides | product text and Java gates | 2026-12-21 |
| G2 | platform:WPA-association | Wi-Fi credentials | Connect does not request Wi-Fi password; protected association remains | .prd/11-pairing-and-wifi.md | ✅ | OS association still needs credential | pairing_guides | docs/product text | 2026-12-21 |
| G3 | feat/approval-first | normal Connect | MacTrust is used for menu All apps | desktop/mac_menu.go, app/.../MacTrust.java | ✅ | physical approval not run | mac_engine | JavaApproval and menu self-test | 2026-12-21 |

## R2 — closed 2026-12-21

- measured P1✅ P3✅ P4✅ · result: approval-first implementation, Android UI/identity, bilingual docs, CI and v0.3.7 stable release are complete; P2 remains an explicit fallback only for unavailable MacTrust builds · closed rows: P1, P3, P4 · commit/PR: 5e5047e / PR #25 / v0.3.7

### Closed rows

| ID | Source | Universe Item | Observable Acceptance | AS-IS Evidence | Status | Gap | Dispatch | Verification Evidence | Last Measured |
|---|---|---|---|---|---|---|---|---|---|
| P1 | feat/approval-first | Mac primary flow | Mac QR/key approval and helper startup are wired | desktop/mac_menu.go, ui/macos/main.swift | ✅ | physical admin prompt not run | mac_engine, mac_join | CI + 176 renders + JavaApproval | 2026-12-21 |
| P3 | feat/approval-first | Android approval UI | Mac pending, one-tap, remembered, unblock and QR states render | MainActivity.java, MacTrust.java, WifiJoinQr.java | ✅ | physical phone UI not run | android_start | SDK36 compile, consent/QR tests, dual emulator | 2026-12-21 |
| P4 | feat/approval-first | docs/release | English/Korean docs and v0.3.7 stable assets are current | README*, docs/*, release v0.3.7 | ✅ | inventory dispatch denied by GitHub integration | pairing_guides | product text, policy, CI, checksums, Homebrew 0.3.7 | 2026-12-21 |

## R3 — closed 2026-12-21

- measured P2✅ · result: rotating six-digit fallback remains bounded, single-use and separate from traffic approval. Windows/Linux/terminal temporary Connect approval uses a distinct per-process key.

### Closed rows

| ID | Source | Universe Item | Observable Acceptance | AS-IS Evidence | Status | Gap | Dispatch | Verification Evidence | Last Measured |
|---|---|---|---|---|---|---|---|---|---|
| P2 | release038 | Rotating fallback and manual Connect | six-digit selection and temporary Connect keys cannot persist or bypass phone approval | ApprovalCode.java, MacTrust.java, desktop/manual_approval.go | ✅ | physical UI remains external | pairing | ApprovalCode, MacTrust, Java/Go interop, Go race/vet | 2026-12-21 |
