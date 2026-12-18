# Measuring relay performance

Use the phone's built-in comparison to choose a relay mode. Use a laptop download to measure how long a file takes over Wi-Fi and the phone's internet connection. The two tests measure different parts of the trip.

## Check your phone

1. Open **Settings → Proxy → Compare on this phone**. Each path gets one warm-up and three timed 1 MiB transfers on loopback. The app checks the payload and verifies that the kernel path actually moved data. The result is the median for each mode, measured from the trigger after tunnel setup to the last payload byte. This takes no mobile data.
2. Select **Kernel relay (splice)** or turn it off, save and start sharing. For a large download, the **Kernel relay** counter shows the bytes that took the kernel path. A session byte limit keeps the relay on the standard path.
3. To check end-to-end performance, alternate modes on the same phone and laptop. Use the same uncached HTTPS file, signal conditions and session settings. Record time to first byte and total download time separately. Repeat with the screen locked and, if useful, with two simultaneous downloads. These transfers can count against a data allowance.

See [screen lock diagnostics](CONNECT.md#test-with-the-screen-locked) to investigate interrupted sessions.

## Connection setup

If the preferred TCP connection stalls and the next vetted address belongs to the other IP family, [the connector](../app/src/main/java/ai/twolab/relay/Upstream.java) can try that address after 225 ms. It uses the same Android network and the original deadline. Only the winning socket carries application data. Up to four workers handle alternate attempts. The [stall test](../tests/UpstreamTest.java) isolates address selection from DNS, TLS and the mobile network.

## Data path

[LocalProxy](../app/src/main/java/ai/twolab/relay/LocalProxy.java) drains any buffered data and forwards at least 32 KiB per direction through Java. For eligible streams, the [Android adapter](../app/src/main/java/ai/twolab/relay/KernelRelay.java) then duplicates the socket descriptors. The [ARM64 loop](../app/src/main/cpp/pump_arm64.S) or [C loop](../app/src/main/cpp/pump.c) calls `splice` to move up to 64 KiB per batch through a private kernel pipe. This avoids bringing those payload bytes into Java arrays. The kernel and drivers may still copy data internally.

Both directions of a CONNECT tunnel and unbounded HTTP responses qualify. Fixed-length request bodies stay in Java so the proxy can enforce the declared length. Each active pipe uses four extra descriptors. Up to 32 directions can use pipes at once. If no pipe is available, normal copying continues. Recoverable write failures drain outstanding bytes before returning to Java. Irrecoverable errors close the connection.

## Capacity and memory

The default limit is 128 simultaneous forwards across approved devices, adjustable from 16 to 192. One browser can open many connections. Eight extra workers leave room for setup and status requests. When the slots are full a forward receives HTTP 503 if a worker is free. If all workers are busy, the proxy closes the incoming socket.

Each direction starts with an 8 KiB buffer. Up to 64 directions can hold 64 KiB buffers, a total of 4 MiB for those large buffers. Socket buffers, thread stacks and other allocations are additional. Idle TCP connections on ports 80 and 443 time out after 180 seconds. Other TCP ports have a two-hour idle timeout. Device approvals have their own timer. The [capacity test](../tests/LocalProxyTest.java) checks 16 and 128 simultaneous tunnels, overload handling, bidirectional traffic, revocation and recovery.

## Full tunnel

Connect uses one TCP connection per stream and reuses 32 KiB copy buffers. It sends datagrams over one connected UDP socket, with a bounded queue per flow. The Android selector reuses a direct byte buffer. DNS flows expire after five idle seconds, other UDP flows after one idle minute. Connect admits up to 64 simultaneous datagram flows per laptop, including pending echo requests. The phone admits 192 UDP flows across laptops and up to four concurrent echo workers.

Run `cd desktop && go test -run '^$' -bench 'Benchmark(Stack|Tunnel)' -benchmem` for the per-packet costs. This measures local work only. Measure end-to-end throughput separately on a paired phone and laptop. The desktop TUN interface and user-space TCP/IP stack copy some payload data even when the Android kernel relay is active.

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

For Java alone, run `bash bench/linux/run.sh A 1 2`. For cancellation and descriptor cleanup, run `bash bench/linux/cancel.sh`. For a native-only check, run `bash scripts/test-native.sh --bench`. The host adapter uses Linux file descriptors and a loopback dialer. These tests exclude Android scheduling, DNS, TLS, Wi-Fi and carrier service.

## Installed Android app

With a single APK installed on a USB debugging device, run `bash scripts/bench-android.sh SERIAL 8 5` from the repository root. Use the serial from `adb devices`. The harness needs JDK 21, Android Platform Tools, SDK platform 37.0 and Build Tools 35.0.0. It copies temporary benchmark code to the device, loads the installed proxy in a separate shell process, runs direct and Java CONNECT transfers over loopback and removes the harness.
