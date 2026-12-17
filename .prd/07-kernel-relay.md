# Bulk transfer on Android

Long transfers should spend less time moving the same bytes through the phone app. Short connections should avoid extra pipe setup. A user must be able to tell whether this path is active and turn it off. The first milestone measures local transport. Mobile-network performance remains an independent device test.

| ID | Acceptance |
|---|---|
| T32 | Use a kernel pipe after the first 32 KiB of an eligible direction. Exercise ARM64 assembly and the portable C path. Test partial writes, interruptions, unsupported endpoints, early EOF, cancellation and concurrent bidirectional traffic. |
| T33 | Keep accounting per IP. Preserve byte budgets, HTTP framing and revocation. Display kernel bytes, provide a saved switch and keep standard forwarding when unavailable. |
| T34 | Offer an opt-in, local-only comparison with payload verification and automatic cleanup. Publish repeated comparisons to preview 6 with controls and limitations. |

See [implementation and measurements](../docs/PERFORMANCE.md#preview-7). The experiment cannot demonstrate carrier classification, Wi-Fi range or world-leading speed.
