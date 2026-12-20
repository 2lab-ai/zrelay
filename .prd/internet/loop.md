Status: in-progress

# No-install Internet convergence

## Round 1 plan

1. Auto-start the bundled Connect helper from the Mac menu app.
2. Require All apps for full Internet and show a distinct error when only browser mode is available.
3. Keep administrator approval, route conflict checks and rollback unchanged.
4. Add macOS self-tests for launch-on-start and explicit All apps messaging.
5. Update bilingual docs, bump the release and verify CI and published assets.

## Open work units

| ID | Status | Scope | Evidence |
|---|---|---|---|
| I1 | 🟡 | Mac app automatic helper startup | `.prd/12-no-install-internet.md` |
| I2 | 🟡 | All apps requirement and clear error | `.prd/12-no-install-internet.md` |
| I3 | 🟡 | Bilingual docs, tests and release | `.prd/12-no-install-internet.md` |

## Open gaps

| ID | Status | Gap | Source |
|---|---|---|---|
| G1 | 🟡 | Current Mac app requires a manual Connect click | current-ui |
| G2 | 🟡 | Approval can be mistaken for Internet readiness when All apps is off | current-flow |

## Build facts

- 0.3.5 source branch passed local Go tests/vet and macOS menu self-test before release.
- The existing Darwin native C host probe is Linux-only and remains a separate portability failure.
- 0.3.6 local Go tests/vet, product text, policy, Play profiles and macOS menu self-test pass.
