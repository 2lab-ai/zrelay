Status: in-progress

# No-install Internet convergence

## Round 3 plan

Verify scan, association, approval and a proxied web response as separate outcomes. Worktree: `.worktrees/feat-release038`, branch `feat/release038`. Keep the installed Mac application unchanged.

## Open work units

| ID | Status | Scope | Evidence |
|---|---|---|---|
| I6 | 🚪 | Physical radio, carrier and OEM camera verification | Android + Mac + second phone |

## Open gaps

| ID | Status | Gap | Source |
|---|---|---|---|

## Build facts

- 0.3.5 source branch passed local Go tests/vet and macOS menu self-test before release.
- The existing Darwin native C host probe is Linux-only and remains a separate portability failure.
- 0.3.6 local Go tests/vet, product text, policy, Play profiles and macOS menu self-test pass.
- 2026-12-21: Android36 dual-emulator sender hotspot → zRelay-free receiver verified DNS, ping and Chrome `example.org`; sender mobile data was emulated and recipient mobile data was 0. After hotspot stop, recipient route became unreachable. This is an emulator receipt, not physical/carrier acceptance.
- 2026-12-21: Private zRelay Wi-Fi dual-emulator receipt verified system QR association, no receiver package, receiver mobile data disabled, per-network proxy, pending IP, Allow web, local HTTP, HTTPS CONNECT 443 and TLS 1.3 responses from three public hosts. CONNECT 22 stayed blocked. This remains emulator evidence, not physical/carrier acceptance.
