package ai.twolab.relay;

import com.sun.management.ThreadMXBean;
import java.io.BufferedInputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.lang.management.ManagementFactory;
import java.lang.management.ThreadInfo;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Locale;
import java.util.Random;

/** OpenJDK loopback. Allocation and CPU counters cover relay threads only, not the test peer. */
public final class UdpBench {
    private static final int SIZE = 1200, BATCH = 8, SESSIONS = 64, WARMUP = 2048, ROUNDS = 8192;
    private static final byte[] REQUEST = "ZUDP bench.invalid:443 HTTP/1.1\r\nHost: bench.invalid:443\r\n\r\n"
            .getBytes(StandardCharsets.US_ASCII);
    private static final byte[] OK = "HTTP/1.1 200 Connection Established\r\nX-ZRelay-Capacity: 16\r\n\r\n"
            .getBytes(StandardCharsets.US_ASCII);
    private static final ThreadMXBean METER = ManagementFactory.getPlatformMXBean(ThreadMXBean.class);
    private final byte[] frames = new byte[BATCH * (SIZE + 2)], payload = new byte[SIZE + 1];
    private final DatagramPacket packet = new DatagramPacket(payload, payload.length);

    UdpBench() {
        new Random(42).nextBytes(frames);
        for (int i = 0; i < frames.length; i += SIZE + 2) {
            frames[i] = (byte)(SIZE >>> 8);
            frames[i + 1] = (byte)SIZE;
        }
    }

    private static final class Sample {
        long allocated, cpu;
        Sample() {
            for (ThreadInfo t : METER.getThreadInfo(METER.getAllThreadIds())) {
                if (t == null || !t.getThreadName().startsWith("zRelay-")) continue;
                long bytes = METER.getThreadAllocatedBytes(t.getThreadId());
                long nanos = METER.getThreadCpuTime(t.getThreadId());
                if (bytes < 0 || nanos < 0) throw new IllegalStateException("Relay counters unavailable");
                allocated += bytes;
                cpu += nanos;
            }
        }
    }

    private void exchange(Socket c, DataInputStream in, DatagramSocket peer, int count) throws IOException {
        c.getOutputStream().write(frames, 0, count * (SIZE + 2));
        for (int i = 0; i < count; ++i) {
            packet.setLength(payload.length);
            peer.receive(packet);
            if (packet.getLength() != SIZE) throw new IOException("Invalid datagram");
            peer.send(packet);
        }
        for (int i = 0; i < count; ++i) {
            if (in.readUnsignedShort() != SIZE) throw new IOException("Invalid frame");
            in.readFully(payload, 0, SIZE);
            int start = i * (SIZE + 2) + 2;
            if (!Arrays.equals(frames, start, start + SIZE, payload, 0, SIZE))
                throw new IOException("Corrupt or reordered payload");
        }
    }

    private void session(DatagramSocket peer, int port, boolean bulk) throws IOException {
        try (Socket c = new Socket(peer.getLocalAddress(), port)) {
            c.setTcpNoDelay(true);
            c.setSoTimeout(4000);
            c.getOutputStream().write(REQUEST);
            DataInputStream in = new DataInputStream(new BufferedInputStream(c.getInputStream()));
            byte[] status = new byte[OK.length];
            in.readFully(status);
            if (!Arrays.equals(status, OK)) throw new IOException("ZUDP rejected");
            exchange(c, in, peer, 1);
            if (!bulk) return;
            for (int i = 0; i < WARMUP; ++i) exchange(c, in, peer, BATCH);
            Sample before = new Sample();
            long start = System.nanoTime();
            for (int i = 0; i < ROUNDS; ++i) exchange(c, in, peer, BATCH);
            long elapsed = System.nanoTime() - start;
            Sample after = new Sample();
            double n = ROUNDS * BATCH;
            System.out.printf(Locale.ROOT, "%.0f echoes/s, %.1f B/echo, %.3f CPU us/echo%n",
                    n * 1e9 / elapsed, (after.allocated - before.allocated) / n, (after.cpu - before.cpu) / n / 1000);
        }
    }

    public static void main(String[] args) throws IOException {
        Inet4Address bind = (Inet4Address)InetAddress.getByName("127.0.0.1");
        UdpBench bench = new UdpBench();
        SessionMeter gate = new SessionMeter(new LocalProxy.Gate() {
            public boolean local(String ip) { return "127.0.0.1".equals(ip); }
            public boolean allowed(String ip) { return local(ip); }
            public boolean full(String ip) { return local(ip); }
            public LocalProxy.State status(String ip, boolean register) { return LocalProxy.State.APPROVED; }
            public void bytes(String ip, long up, long down) {}
        }, 0);
        try (DatagramSocket peer = new DatagramSocket(0, bind);
             LocalProxy relay = new LocalProxy(bind, 0, gate, (h,p) -> { throw new AssertionError("TCP"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true,
                     (h,p) -> new LocalProxy.UdpEndpoint(new DatagramSocket(0, bind),
                             (InetSocketAddress)peer.getLocalSocketAddress()), null)) {
            peer.setSoTimeout(4000);
            for (int i = 0; i < 16; ++i) bench.session(peer, relay.port(), false);
            Sample before = new Sample();
            for (int i = 0; i < SESSIONS; ++i) bench.session(peer, relay.port(), false);
            Sample after = new Sample();
            System.out.printf(Locale.ROOT, "%d sessions with one %d B echo, %.1f B/session%n",
                    SESSIONS, SIZE, (after.allocated - before.allocated) / (double)SESSIONS);
            bench.session(peer, relay.port(), true);
            long echoes = 16 + SESSIONS + 1 + (WARMUP + ROUNDS) * BATCH;
            long expected = 2L * SIZE * echoes;
            long deadline = System.nanoTime() + 1_000_000_000L;
            while (gate.total() < expected && System.nanoTime() < deadline) Thread.yield();
            if (gate.total() != expected) throw new AssertionError("Incorrect relay byte count");
        }
    }
}
