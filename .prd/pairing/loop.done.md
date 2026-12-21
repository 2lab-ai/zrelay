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
