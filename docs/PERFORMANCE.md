# CONNECT performance

Preview 3 raises the default limit from 48 to 128 simultaneous TCP forwards. On Linux, 128 loopback tunnels carried distinct payloads in both directions at the same time. Separate throughput tests used one or two streams. Phone throughput and the number of Wi-Fi clients a handset can support remain unmeasured.

## Capacity and memory · 2026-12-18

- The setting accepts 16–192 active forwards across all approved devices. A single browser can use several forwards. The limit places no quota on device approvals.
- Eight extra request workers leave room for the setup page, status, PAC and signed probes while all forwarding slots are occupied. An excess forward receives HTTP 503 when a worker is available. If even the request workers are saturated, the proxy closes the new socket.
- Each CONNECT direction starts with an 8 KiB copy buffer. After a full read it can grow to 64 KiB. Up to 64 directions can hold large buffers at once, totaling 4 MiB for those buffers. Others can continue at 8 KiB. With 128 tunnels, the initial directional buffers total 2 MiB. These figures exclude request headers, thread stacks, socket buffers and other allocations.
- The proxy enables TCP_NODELAY on client sockets and retires unused pool threads after 15 seconds. The 180-second idle TCP timeout is independent of the device approval timer. Setting the latter to 0 keeps the approval until revocation or session end.

The [loopback test](../tests/LocalProxyTest.java) holds every tunnel open, verifies that both HTTP and CONNECT reject excess work without dialing upstream, checks status and PAC access, sends unique payloads in both directions, revokes the group and opens a replacement tunnel. The 16- and 128-tunnel tests passed three times with a 48 MiB JVM heap limit. An additional local run substituted the maximum of 192 for 128 and passed with a 32 MiB JVM heap limit. Native allocations are outside those heap limits. The standard build runs the 16- and 128-tunnel cases.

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

### Installed Android build

On your development machine, use your own USB debugging device, an installed zRelay preview, JDK 21, SDK Platform Tools, platform 37.0 and build-tools 35.0.0. Run `bash scripts/bench-android.sh SERIAL 8 5` with the serial displayed by `adb devices`. The script loads the relay from the installed APK and copies a temporary benchmark harness to the device. It runs in a separate shell process using only loopback, then removes the harness. For end-to-end testing over Wi-Fi use [Connect diagnostics](CONNECT.md#test-with-the-screen-locked).

## Preview 3 measurements · 2026-12-18

Linux x86-64, OpenJDK 21.0.13.1, 64 MiB per stream, three warmups and nine measured rounds. The four runs used preview 3, preview 2, preview 2, preview 3 in that order. Each row gives the range of two run medians. The [preview 2 source](https://github.com/2lab-ai/zrelay/tree/v0.2.0-preview.2) used LocalProxy blob `55bac3fcad`. The pre-release benchmark used `9abe5743e0` before the listener shutdown fix. A separate run of the final forwarding code (`1949c0078d`) reached 1,425.0 MiB/s at 1.881 ms with one CONNECT stream and 2,848.2 MiB/s at 1.128 ms with two. All verification checks passed in that run.

| Streams | Build | Direct TCP (MiB/s) | CONNECT (MiB/s) | CONNECT first byte (ms) |
|---:|---|---:|---:|---:|
| 1 | Preview 2 | 1,783.9–2,199.1 | 989.8–1,243.6 | 1.545–1.782 |
| 1 | Preview 3 | 2,089.4–2,196.7 | 1,232.4–1,243.4 | 1.417–1.490 |
| 2 | Preview 2 | 3,702.8–4,228.5 | 1,896.2–1,969.5 | 2.172–2.316 |
| 2 | Preview 3 | 3,733.0–4,018.5 | 2,023.6–2,065.1 | 1.479–1.528 |

All payload lengths, CRC32 checks and tunnel byte counts passed. Preview 3 had shorter first-byte times and higher two-stream rates in this series. Single-stream rates overlapped. An earlier standalone preview 2 run reached 1,792.0 MiB/s with one stream and 1,886.4 MiB/s with two. Host variation and the small sample make sustained speedup uncertain.

## Device runtime checks · 2026-12-18

The Android 12 x86 software emulator loaded the installed APK’s proxy classes. One MiB per stream, three warmups and three measured rounds passed every length, CRC32 and byte-accounting check. The emulator measured 2.2 MiB/s and 4.3 MiB/s via CONNECT for one and two streams. CPU emulation dominates these rates. Do not use them to estimate handset throughput.

With the charger disconnected in the emulator, Wi-Fi Direct stayed active during 134 seconds of screen-off sleep. Two synthetic local addresses made 32 sets of signed HTTP, signed UDP and PAC requests without failure. Of these, 24 sets began and finished during sleep. Removing the app task via Android’s task manager left the foreground service running. The explicit Stop action released its ports and CPU lock. After sharing restarted the displayed password and pairing code matched the earlier values, and both addresses were pending approval again.

## Historical comparison · 2026-12-17

Linux x86-64, OpenJDK 21.0.13.1, default sample. Each row shows the range of two run medians, measured in baseline, preview, preview, baseline order. The baseline used the source tree at [f8b158c](https://github.com/2lab-ai/zrelay/commit/f8b158c968cac09aeed4f94154588a9ea17f59d0) with the new gate's unused `status` method removed from the harness. The preview used LocalProxy blob `71db383302`.

| Streams | Build | Direct TCP (MiB/s) | CONNECT (MiB/s) | CONNECT first byte (ms) |
|---:|---|---:|---:|---:|
| 1 | Baseline | 1,692–2,309 | 1,222–1,382 | 1.89–2.10 |
| 1 | Preview | 1,850–2,467 | 1,185–1,315 | 1.37–1.53 |
| 2 | Baseline | 3,370–3,781 | 1,673–1,940 | 1.38–1.52 |
| 2 | Preview | 4,170–4,274 | 2,185–2,666 | 1.14–1.24 |

## Earlier buffer experiments

A separate sweep on temporary builds varied the copy buffer before the header changes. In two runs per size, 64 KiB led the single-stream tests at 8, 16, 32 and 64 KiB using 64 MiB payloads. A 48 MiB sweep of 32, 64 and 128 KiB showed no consistent benefit from 128 KiB. The previous fixed 64 KiB design allocated 6 MiB of directional copy buffers for 48 simultaneous CONNECT tunnels.

For a real-world comparison, keep the devices, signal, origin and payload fixed. Alternate baseline and preview runs, and report each laptop's completion time, both laptops' combined rate and phone temperature. Mobile transfers may count against a carrier allowance.
