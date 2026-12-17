# CONNECT performance

The preview uses a 64 KiB buffer per transfer direction and parses request headers in chunks. The two-stream loopback tests completed faster in the preview. Single-stream results overlapped, and the direct TCP control varied enough that these runs cannot establish a speedup on a phone.

## Reproduce

Run from the repository root with Bash and JDK 17 or 21. The benchmark uses only 127.0.0.1 and transfers no mobile data.

```bash
bash scripts/bench.sh            # 64 MiB per stream, 9 measured rounds
bash scripts/bench.sh 128 15     # larger sample
```

Each run alternates direct TCP and the actual Java HTTP CONNECT proxy for three warmups and then the measured rounds. The local origin sends a deterministic payload after receiving a one-byte trigger. Every transfer must pass length and CRC32 checks. The test also checks the aggregate byte counts at the proxy.

- **Rate** is the median aggregate payload per second, including socket setup, verification and end of stream. Two streams share one proxy.
- **First byte** is the median time per connection from opening the socket through receiving the first origin byte. For CONNECT this includes the proxy handshake.
- The harness uses an approved test gate and a loopback dialer. It excludes Android scheduling, real clients, Wi-Fi, cellular service, DNS, TLS and production quota checks.

## Measurements · 2026-12-17

Linux x86-64, OpenJDK 21.0.13.1, default sample. Each row shows the range of two run medians, measured in baseline, preview, preview, baseline order. The baseline used the source tree at [f8b158c](https://github.com/2lab-ai/zrelay/commit/f8b158c968cac09aeed4f94154588a9ea17f59d0) with the new gate's unused `status` method removed from the harness. The preview used LocalProxy blob `71db383302`.

| Streams | Build | Direct TCP (MiB/s) | CONNECT (MiB/s) | CONNECT first byte (ms) |
|---:|---|---:|---:|---:|
| 1 | Baseline | 1,692–2,309 | 1,222–1,382 | 1.89–2.10 |
| 1 | Preview | 1,850–2,467 | 1,185–1,315 | 1.37–1.53 |
| 2 | Baseline | 3,370–3,781 | 1,673–1,940 | 1.38–1.52 |
| 2 | Preview | 4,170–4,274 | 2,185–2,666 | 1.14–1.24 |

## Buffer choice

A separate sweep on temporary builds varied the copy buffer before the header changes. In two runs per size, 64 KiB led the single-stream tests at 8, 16, 32 and 64 KiB using 64 MiB payloads. A 48 MiB sweep of 32, 64 and 128 KiB showed no consistent benefit from 128 KiB. At 48 simultaneous CONNECT tunnels, two 64 KiB buffers each require 6 MiB in total, plus headers, sockets and thread stacks.

For a real-world comparison, keep the devices, signal, origin and payload fixed. Alternate baseline and preview runs, and report each laptop's completion time, both laptops' combined rate and phone temperature. Mobile transfers may count against a carrier allowance.
