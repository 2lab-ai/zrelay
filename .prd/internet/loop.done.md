# internet — done (append-only)

## R1 — closed 2026-12-21

- measured I4✅ I5✅ I1✅ I2✅ G1✅ G2✅ · result: All apps default, Wi-Fi handoff, bundled helper startup, guest QR and Android hotspot route verified in emulator; physical route remains open · closed rows: I4, I5, I1, I2, G1, G2 · commit/PR: pending

### Closed rows

| ID | Source | Universe Item | Observable Acceptance | AS-IS Evidence | Status | Gap | Dispatch | Verification Evidence | Last Measured |
|---|---|---|---|---|---|---|---|---|---|
| I4 | feat/approval-first | All apps default and Wi-Fi transition | new/reset defaults on, settings handoff resumes after disconnect | RelaySettings.java, WifiHandoff.java | ✅ | OEM physical settings untested | android_start | Settings/Wi-Fi handoff tests, emulator screen | 2026-12-21 |
| I5 | feat/approval-first | no-install guest path | hotspot settings path and private QR web proxy are explicit | GuestAccess.java, WifiJoinQr.java | ✅ | carrier/physical limitations | android_start | Android36 dual emulator Chrome HTTPS and QR Vision | 2026-12-21 |
| I1 | feat/approval-first | automatic Mac helper | bundled Connect starts on app launch and waits for approval | ui/macos/main.swift | ✅ | physical admin prompt not run | mac_engine | macOS dual-arch self-test | 2026-12-21 |
| I2 | allAppsRequired | full Internet gate | browser-only phone cannot claim full Mac Internet | desktop/main.go | ✅ | physical All apps not run | mac_engine | menu tests and JavaApproval | 2026-12-21 |
| G1 | feat/approval-first | manual helper click | no click is needed for bundled Mac helper | ui/macos/main.swift | ✅ | none in fixture | mac_engine | 176 offline renders | 2026-12-21 |
| G2 | allAppsRequired | misleading approval | approval without All apps displays an actionable error | desktop/main.go | ✅ | physical UI not run | mac_engine | menu error tests | 2026-12-21 |
