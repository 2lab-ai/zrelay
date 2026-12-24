# Measuring transfer performance

A laptop download measures how long a file takes over Wi-Fi and the phone’s internet connection. Compare the two transfer modes of direct web proxy connections with it.

## Check your phone

1. Turn **Settings → Advanced → Faster file transfers** on or off, save and start sharing. The info symbol beside it shows the bytes that took the kernel path in this session. A data limit keeps the standard transfer.
2. Alternate the modes on the same phone and laptop. Use the same uncached HTTPS file, signal conditions and session settings. Record time to first byte and total download time separately. Repeat with the screen locked and, if useful, with two simultaneous downloads. These transfers can count against a data allowance.

See [screen lock diagnostics](CONNECT.md#test-with-the-screen-locked) to investigate interrupted sessions.

## Check battery use

Measure idle sharing and downloads separately. For an idle test, keep the same laptop connected with no downloads, close the setup page and lock the phone. For an active test, use the same file, connection count and duration. Repeat both with the same screen state, starting charge, signal, temperature and background apps. Alternate test order. Record charge consumed per hour at idle and per GiB during transfers. Include an idle baseline with sharing off. A short run with no change in the displayed battery percentage is inconclusive.

Keep **Keep sharing when locked** unchanged during a comparison. This option retains a partial wake lock to protect the connection. Stop sharing when finished to release it. CPU time, allocated bytes and timer counts help explain a result, but none measures energy directly.

## Connection setup

For a direct request by hostname, if the preferred TCP connection stalls and the next vetted address belongs to the other IP family, [the connector](../app/src/main/java/ai/twolab/relay/Upstream.java) can try that address after 225 ms. It uses the same Android network and the original deadline. Only the winning socket carries application data. Up to four workers handle alternate attempts. The [stall test](../tests/UpstreamTest.java) isolates address selection from DNS, TLS and the mobile network.

## Data path

In multiplexed **All apps** mode, [Connect](../desktop/mux.go) shares up to four TCP connections over Wi-Fi. On the phone, [MuxServer](../app/src/main/java/ai/twolab/relay/MuxServer.java) uses one selector and worker per shared connection to process many TCP and UDP streams. Each TCP stream needs its own socket to the destination. With UDP source sharing negotiated, streams from the same laptop socket and IP family can share one phone socket within a single Wi-Fi connection and upstream network. Each stream still counts toward the limit. The phone validates each destination and routes replies only to the stream that contacted the exact address and port. Multiplexed streams use framed I/O and never use `splice`.

Each side tells the other how much a stream may send before it is confirmed. That amount follows the speed of the stream and the round trip between laptop and phone ([Connect](../desktop/mux_credit.go), [phone](../app/src/main/java/ai/twolab/relay/CreditTuner.java)). It covers at least one round trip, so a distant or sleeping phone does not slow a transfer down, and it stays small enough that no long line forms in the Wi-Fi. If answers get late, both sides briefly send less to find out whether their own data is the reason. With an older app on either side the amount is fixed at 64 KB.

A phone takes an upload over Wi-Fi faster than the mobile network carries it away. Everything beyond that waits in the phone in one line, together with the data of all other apps. [UploadPace](../app/src/main/java/ai/twolab/relay/UploadPace.java) on the phone therefore keeps the uploads of all connected devices together just below the speed of the mobile network. The rest waits where new connections and small flows pass it. To find that speed, the phone asks a public DNS server up to ten small questions per second while more than 64 KB per second are uploaded, and slows the uploads down if several answers in a row are late. If they stay late, the phone lowers the speed further and compares what leaves with what the other ends confirmed to the kernel. If all of it arrives and the answers do not get faster, the network is only farther away, and the uploads get their speed back, over TCP within about 5 seconds. This costs a small part of the upload speed. The time to open the connection for the questions tells how long a round trip is without waiting. Without answers there is no limit. The [test](../tests/UploadPaceTest.java) runs on an emulated mobile network. Interruptions of the mobile network itself still delay everything.

For direct transfers, [LocalProxy](../app/src/main/java/ai/twolab/relay/LocalProxy.java) drains any buffered data and forwards at least 32 KiB of a download through Java. For eligible streams, the [Android adapter](../app/src/main/java/ai/twolab/relay/KernelRelay.java) then duplicates the socket descriptors. The [ARM64 loop](../app/src/main/cpp/pump_arm64.S) or [C loop](../app/src/main/cpp/pump.c) calls `splice` to move up to 64 KiB per batch through a private kernel pipe. This avoids bringing those payload bytes into Java arrays. The kernel and drivers may still copy data internally.

The download direction of a CONNECT tunnel and unbounded HTTP responses qualify. Uploads stay in Java so that they can follow the speed of the mobile network. Each active pipe uses four extra descriptors. Up to 32 directions can use pipes at once. If no pipe is available, normal copying continues. Recoverable write failures drain outstanding bytes before returning to Java. Irrecoverable errors close the connection.

## Capacity and memory

Approved devices share a budget of 16–32,768 simultaneous forwards (default 32,768). At session start, if the phone can read its process file limit and open descriptor count, it reduces the advertised capacity as needed to leave room for control traffic, listeners, shared connections and kernel pipes. Memory, network and destination limits can reduce actual capacity further.

Direct forwards share that budget and have a separate ceiling of 192. The upload and client worker pools allow eight workers beyond the direct limit. Multiplexing adds up to 16 carrier workers across the phone, with at most four carriers per approved laptop IP. The process may advertise fewer when file descriptors are constrained. A busy proxy can return HTTP 503 for a direct request or BUSY for a new stream. If all client workers are occupied, the proxy closes the incoming socket.

On the direct path each direction starts with an 8 KiB buffer. Up to 64 directions can hold 64 KiB buffers, a total of 4 MiB for those large buffers. Socket buffers, thread stacks and other allocations are additional. Idle TCP connections time out after 180 seconds. Device approvals have their own timer. The [capacity test](../tests/LocalProxyTest.java) checks 16 and 128 simultaneous tunnels, overload handling, bidirectional traffic, revocation and recovery.

Run `bash scripts/test-transport.sh` for the Go and Java loopback checks. On an isolated host with at least 65,536 open files per process, run `ZRELAY_MUX_SCALE=1 bash scripts/test-transport.sh` for the [multiplexing test](../desktop/mux_interop_test.go). It holds 30,000 TCP sockets open at the destinations before exchanging distinct data on each stream. It also checks byte counts, revocation and a fresh approval. This tests host capacity. It does not establish how many connections an Android device or mobile network can sustain.

For direct UDP, the phone reuses its request buffer for outbound frames. Only larger frames grow that buffer. The receive side reserves a full datagram plus an extra byte to detect oversized replies. On the laptop, the all-apps tunnel copies incoming packets into stack-owned storage once and reuses the outgoing TUN buffer. Every packet costs the laptop about the same time, no matter how much it carries. TCP ends in Connect, so on macOS and Linux the virtual adapter takes packets of up to 16 KB. Datagrams go on to the internet as they are, so an app may still send them in packets of up to 1,360 bytes only. For larger ones [Connect](../desktop/packet_echo.go) answers like a router with a smaller link, or forwards them whole if they may be split. UDP replies fitting in the handshake reader borrow its storage until the write completes.

## Background work

- An empty proxy has no scheduled socket sweep. Direct connections and shared Wi-Fi connections use one alarm for the nearest deadline. Each multiplexing worker also checks its own stream deadlines. When a byte limit is set, active sessions still check for exhaustion at least once a second.
- With no idle or stop timer set, the service checks a healthy link every four seconds. Faults and Wi-Fi change notifications bring checks forward. The local page pauses status requests in hidden tabs and refreshes when visible.
- The All apps helper requests a signed session and approval check together. The signature covers the challenge, phone identity, session, mode and the laptop address observed by the phone. A signed identity-only reply still requires a separate approval request. A denial or invalid signature stops the check. Health checks never renew an idle grant.

## Linux benchmark

Run from the repository root using Bash, Linux, OpenJDK 21 with JNI headers, a C compiler, GNU core utilities and Python 3. Set `JAVA_HOME` to the JDK root. All sockets are local. Each process compares direct TCP with the same CONNECT proxy, using one and two streams. Mode A runs Java forwarding. Mode B enables the JNI splice adapter. Both use the same compiled classes and fixture.

```bash
# Quick check with 1 MiB per stream and two timed rounds
bash bench/linux/run.sh AB 1 2

# Balanced run with 32 MiB per stream and nine timed rounds
logs=$(mktemp -d)
bash bench/linux/run.sh ABBA > "$logs/abba.log" 2>&1
bash bench/linux/run.sh BAAB > "$logs/baab.log" 2>&1
python3 bench/linux/summarize.py "$logs/abba.log" "$logs/baab.log"
```

The benchmark runs three warm-ups for each configuration. Each transfer must pass length and CRC32 checks. The proxy's aggregate byte counts must match. Mode B also requires positive kernel bytes and zero recorded fallbacks. The summary rejects mismatched sources, parameters, missing runs and unbalanced samples.

- **Rate** measures combined payload per second across the streams, including socket setup, validation and end of stream.
- **First byte** measures time per connection from socket creation to the first payload byte, including the CONNECT handshake where applicable.
- **Delta** compares the medians of process medians. Higher throughput and lower latency are favorable. Variation in the direct TCP control helps identify host load.

To simulate an origin with limited bandwidth, pass a fourth argument in decimal Mbit/s **per stream**. Compare CONNECT with Direct in the same process. Keep these logs separate from unrestricted runs. Two streams at 500 Mbit/s can send 1,000 Mbit/s together. An origin cap can hide differences in peak throughput. Always check first-byte latency too.

```bash
bash bench/linux/run.sh AB 8 5 100
bash bench/linux/run.sh AB 16 7 500
bash bench/linux/udp.sh
(cd desktop && GOMAXPROCS=1 go test -run '^$' -bench '^BenchmarkPacket' -benchmem -benchtime=300ms -count=5)
```

The UDP loopback benchmark checks 1,200-byte payloads and reports Java allocations on relay threads per new session and per echo. The Go benchmarks isolate TUN packet handling and a short UDP flow with a simulated endpoint. Allocated bytes per operation exclude unrelated work and do not describe the resident memory of either app.

For Java alone, run `bash bench/linux/run.sh A 1 2`. For cancellation and descriptor cleanup, run `bash bench/linux/cancel.sh`. For a native-only check, run `bash scripts/test-native.sh --bench`. The host adapter uses Linux file descriptors and a loopback dialer. These tests exclude Android scheduling, DNS, TLS, Wi-Fi and carrier service.

## Installed Android app

With a single APK installed on a USB debugging device, run `bash scripts/bench-android.sh SERIAL 8 5` from the repository root. Use the serial from `adb devices`. The harness needs JDK 21, Android Platform Tools, SDK platform 37.0 and Build Tools 35.0.0. It copies temporary benchmark code to the device, loads the installed proxy in a separate shell process, runs direct and Java CONNECT transfers over loopback and removes the harness.
