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

## R2 — closed 2026-12-21

- measured I3✅ · result: bilingual docs, code verification, CI, v0.3.7 stable release and Homebrew 0.3.7 are complete; I6 remains open for physical radio/carrier testing · closed rows: I3 · commit/PR: 5e5047e / PR #25 / v0.3.7

### Closed rows

| ID | Source | Universe Item | Observable Acceptance | AS-IS Evidence | Status | Gap | Dispatch | Verification Evidence | Last Measured |
|---|---|---|---|---|---|---|---|---|---|
| I3 | feat/approval-first | docs/tests/release | docs, CI and stable release represent current connection behavior | README*, docs/*, GitHub v0.3.7, Homebrew tap | ✅ | physical radio/carrier tests remain I6 | pairing_guides | product/policy/CI/checksum gates | 2026-12-21 |

## R3 — closed 2026-12-21

- measured I7✅ I8✅ I9✅ I10✅ I11✅ · result: guest QR, web approval, scoped permissions, bilingual setup page, default HTTP/HTTPS consent, Android 36 QA, Go/Java gates, macOS UI self-test, policy and release-preparation checks passed. I6 remains open for physical radio, carrier and OEM camera verification.

### Closed rows

| ID | Source | Universe Item | Observable Acceptance | AS-IS Evidence | Status | Gap | Dispatch | Verification Evidence | Last Measured |
|---|---|---|---|---|---|---|---|---|---|
| I7 | release038 | Guest QR and approval | Standard QR joins private Wi-Fi and web approval appears | GuestAccess.java, WifiJoinQr.java | ✅ | physical OEM scanner remains I6 | android_qr_auto | Android36 system scanner, pending UI and IP approval | 2026-12-21 |
| I8 | release038 | WEB/FULL policy scope | Web approval permits HTTP/HTTPS only and signed/full approval retains all-app paths | NetworkPolicy.java, LocalProxy.java, RelayService.java | ✅ | physical carrier remains I6 | guest_policy | GuestScope, Java interop, TLS 1.3 through AP | 2026-12-21 |
| I9 | release038 | Guest page and diagnostics | /guest renders bilingual proxy/PAC, status and counters | RelayPage.java, PlayPortalTest.java | ✅ | none in emulator render | guest_page | 60 portal combinations, Chromium mobile widths, Android page | 2026-12-21 |
| I10 | release038 | Fresh protocol defaults | New/reset profiles enable HTTP+HTTPS and saved opt-outs persist | RelaySettings.java, SharingNotice.java | ✅ | none in offline gate | settings_consent | consent, profile and policy checks | 2026-12-21 |
| I11 | release038 | QA and docs | source metadata, bilingual docs, privacy, desktop archives and CI inputs agree | README*, docs/*, scripts/* | ✅ | GitHub stable publication remains next irreversible action | release | product text, policy, play profiles, host Java, Go race/vet, macOS self-test | 2026-12-21 |
