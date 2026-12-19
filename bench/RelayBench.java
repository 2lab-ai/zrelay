package ai.twolab.relay;

import java.io.DataInputStream;
import java.io.IOException;
import java.io.InterruptedIOException;
import java.io.OutputStream;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Locale;
import java.util.Random;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.locks.LockSupport;
import java.util.zip.CRC32;

/** JVM transport benchmark. No DNS, TLS, radio or internet access. */
public final class RelayBench {
    private static final int MIB = 1 << 20, WARMUP = 3;
    private static final byte[] REQUEST = ("CONNECT bench.invalid:443 HTTP/1.1\r\n"
            + "Host: bench.invalid:443\r\n\r\n").getBytes(StandardCharsets.US_ASCII);
    private static final byte[] OK = "HTTP/1.1 200 Connection Established\r\n\r\n"
            .getBytes(StandardCharsets.US_ASCII);
    private final Inet4Address loop;
    private final int mib, mbps;
    private final byte[] block = new byte[MIB];
    private final long expected;
    private final ExecutorService workers = Executors.newFixedThreadPool(4, r -> {
        Thread t = new Thread(r, "bench");
        t.setDaemon(true);
        return t;
    });

    RelayBench(int mib, int mbps) throws IOException {
        this.mib = mib;
        this.mbps = mbps;
        loop = (Inet4Address) InetAddress.getByAddress(new byte[]{127, 0, 0, 1});
        new Random(42).nextBytes(block);
        CRC32 crc = new CRC32();
        for (int i = 0; i < mib; i++) crc.update(block);
        expected = crc.getValue();
    }

    private void serve(ServerSocket origin) throws IOException {
        // Match the app listener: one timed accept at a time. Payloads still run concurrently.
        Socket accepted;
        synchronized (origin) { accepted = origin.accept(); }
        try (Socket s = accepted) {
            s.setSoTimeout(10000);
            if (s.getInputStream().read() != 42) throw new IOException("Bad trigger");
            OutputStream out = s.getOutputStream();
            if (mbps == 0) {
                for (int i = 0; i < mib; i++) out.write(block);
            } else {
                pacedSend(out);
            }
        }
    }

    private void pacedSend(OutputStream out) throws IOException {
        // One clock per stream. Use absolute deadlines so scheduler delays do not accumulate.
        int chunk = Math.min(MIB, mbps * 125); // One millisecond at the requested decimal Mbit/s.
        long start = System.nanoTime();
        out.write(block, 0, 1); // Keep the first-byte measurement free of the pacing interval.
        for (int i = 0; i < mib; i++) {
            int offset = i == 0 ? 1 : 0;
            while (offset < MIB) {
                int n = Math.min(chunk, MIB - offset);
                long bytes = (long)i * MIB + offset + n;
                long deadline = start + bytes * 8000L / mbps;
                long wait;
                while ((wait = deadline - System.nanoTime()) > 0) {
                    LockSupport.parkNanos(wait);
                    if (Thread.currentThread().isInterrupted()) throw new InterruptedIOException();
                }
                out.write(block, offset, n);
                offset += n;
            }
        }
    }

    private long download(int port, boolean tunnel) throws IOException {
        CRC32 crc = new CRC32();
        byte[] buffer = new byte[65536];
        long start = System.nanoTime();
        try (Socket s = new Socket(loop, port)) {
            s.setSoTimeout(10000);
            DataInputStream in = new DataInputStream(s.getInputStream());
            OutputStream out = s.getOutputStream();
            if (tunnel) {
                out.write(REQUEST);
                byte[] reply = new byte[OK.length];
                in.readFully(reply);
                if (!Arrays.equals(OK, reply)) throw new IOException("CONNECT rejected");
            }
            out.write(42);
            int first = in.read();
            long latency = System.nanoTime() - start;
            if (first < 0) throw new IOException("Empty payload");
            crc.update(first);
            long count = 1;
            for (int n; (n = in.read(buffer)) != -1;) {
                crc.update(buffer, 0, n);
                count += n;
            }
            if (count != (long) mib * MIB || crc.getValue() != expected)
                throw new IOException("Payload verification failed");
            return latency;
        }
    }

    private void measure(ServerSocket origin, LocalProxy proxy, int streams, int rounds)
            throws Exception {
        // Alternate direct and tunneled rounds. Both include startup, payload checks and EOF.
        double[][] rates = new double[2][rounds], first = new double[2][rounds * streams];
        long timeout = 30 + (mbps == 0 ? 0 : (long)mib * MIB * 8 / (mbps * 1_000_000L));
        for (int r = -WARMUP; r < rounds; r++) {
            for (int mode = 0; mode <= 1; mode++) {
                boolean tunnel = mode == 1;
                int port = tunnel ? proxy.port() : origin.getLocalPort();
                Future<?>[] send = new Future<?>[streams];
                Future<?>[] receive = new Future<?>[streams];
                for (int i = 0; i < streams; i++)
                    send[i] = workers.submit(() -> { serve(origin); return null; });
                long start = System.nanoTime();
                for (int i = 0; i < streams; i++)
                    receive[i] = workers.submit(() -> download(port, tunnel));
                for (int i = 0; i < streams; i++) {
                    long elapsed = (long) receive[i].get(timeout, TimeUnit.SECONDS);
                    if (r >= 0) first[mode][r * streams + i] = elapsed / 1e6;
                }
                long elapsed = System.nanoTime() - start;
                for (Future<?> sender : send) sender.get(10, TimeUnit.SECONDS);
                if (r >= 0) rates[mode][r] = streams * mib * 1e9 / elapsed;
            }
        }
        for (int mode = 0; mode <= 1; mode++)
            System.out.printf(Locale.ROOT, "%-7s %d   %8.1f MiB/s   %6.3f ms%n",
                    mode == 0 ? "Direct" : "CONNECT", streams, median(rates[mode]), median(first[mode]));
    }

    private static double median(double[] x) {
        Arrays.sort(x);
        return (x[x.length / 2] + x[(x.length - 1) / 2]) / 2;
    }

    private void run(int rounds, LocalProxy.Kernel kernel) throws Exception {
        AtomicLong up = new AtomicLong(), down = new AtomicLong();
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            public boolean unmetered() { return true; }
            public boolean local(String ip) { return "127.0.0.1".equals(ip); }
            public LocalProxy.State status(String ip, boolean register) { return LocalProxy.State.APPROVED; }
            public boolean allowed(String ip) { return local(ip); }
            public void bytes(String ip, long sent, long received) {
                if (sent > 0) up.addAndGet(sent);
                if (received > 0) down.addAndGet(received);
            }
        };
        try (ServerSocket origin = new ServerSocket(0, 8, loop);
             LocalProxy proxy = new LocalProxy(loop, 0, gate, (host, port) -> {
                 if (!"bench.invalid".equals(host) || port != 443) throw new IOException("Unknown target");
                 return new Socket(loop, origin.getLocalPort());
             }, true, true, false, LocalProxy.DEFAULT_SESSIONS, kernel)) {
            origin.setSoTimeout(10000);
            // Keep paced logs out of the unrestricted benchmark's summary.
            String cap = mbps == 0 ? "" : "origin " + mbps + " Mbit/s per stream, ";
            System.out.printf("Loopback only, approved test gate, %d MiB/stream, %s%d warmups, %d rounds.%n",
                    mib, cap, WARMUP, rounds);
            System.out.println("Path    N   Median total rate   Median first payload byte");
            measure(origin, proxy, 1, rounds);
            measure(origin, proxy, 2, rounds);
            long transfers = (long) (WARMUP + rounds) * 3;
            if (up.get() != transfers || down.get() != transfers * mib * MIB)
                throw new AssertionError("Tunnel byte accounting failed");
            if (kernel != null) {
                System.out.printf(Locale.ROOT, "Kernel bytes %d, fallbacks %d%n", proxy.kernelBytes(), proxy.fallbacks());
                if (proxy.kernelBytes() == 0 || proxy.fallbacks() != 0)
                    throw new AssertionError("Expected native transfer, not Java fallback");
            }
            System.out.println("PASS: every payload length and CRC32, total tunnel byte counts.");
        } finally {
            workers.shutdownNow();
        }
    }

    public static void main(String[] args) throws Exception {
        int size = args.length > 0 ? Integer.parseInt(args[0]) : 64;
        int rounds = args.length > 1 ? Integer.parseInt(args[1]) : 9;
        boolean splice = args.length > 2 && args[2].equals("splice");
        int rateIndex = splice ? 3 : 2;
        int mbps = args.length > rateIndex ? Integer.parseInt(args[rateIndex]) : 0;
        if (size < 1 || size > 1024 || rounds < 1 || rounds > 1000 || args.length > rateIndex + 1 ||
                (args.length > rateIndex && (mbps < 1 || mbps > 10000)))
            throw new IllegalArgumentException("Usage: RelayBench [MiB 1..1024] [rounds 1..1000] [splice] [Mbit/s per stream 1..10000]");
        LocalProxy.Kernel kernel = null;
        if (splice) {
            kernel = (LocalProxy.Kernel)Class.forName("ai.twolab.relay.KernelRelay")
                    .getDeclaredMethod("available").invoke(null);
            if (kernel == null) throw new AssertionError("Kernel relay unavailable");
        }
        new RelayBench(size, mbps).run(rounds, kernel);
    }
}
