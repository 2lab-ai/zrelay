# Bulk transfer on Android

Long transfers can use a kernel pipe to reduce user-space copying. Short connections avoid the setup cost. The phone shows how many bytes took the kernel path and provides a switch to disable it.

| Requirement | Acceptance |
|---|---|
| T32 · Transfer | Exercise the kernel path after at least 32 KiB. Only downloads are eligible, because [uploads follow the speed of the mobile network](18-upload-delay.md). Cover ARM64 assembly and portable C, partial writes, interruptions, unsupported endpoints, early EOF, cancellation and an upload at the same time. |
| T33 · Accounting | Track bytes by IP. Preserve HTTP framing, revocation and byte budgets. Use standard forwarding when a budget applies or kernel forwarding is unavailable. |
| T34 · Measurement | Offer a local, opt-in comparison with payload verification and automatic cleanup. Alternate standard and kernel forwarding under the same conditions. Report first-byte latency, throughput and the measured kernel byte count. |

[Local measurements](../docs/PERFORMANCE.md) isolate transport costs. Use [physical-device checks](relay/loop.md) for Wi-Fi and mobile-network behavior.
