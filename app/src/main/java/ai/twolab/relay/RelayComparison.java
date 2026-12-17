package ai.twolab.relay;

import java.io.DataInputStream;
import java.io.IOException;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Proxy;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Random;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicLong;

/** Single-client CONNECT comparison. No DNS, system proxy, or external traffic. */
final class RelayComparison {
    static final class Result {
        final double standard, splice;
        Result(double standard, double splice) { this.standard = standard; this.splice = splice; }
    }

    private static final String HOST = "bench.invalid";
    private static final byte[] REQUEST = ("CONNECT " + HOST + ":443 HTTP/1.1\r\nHost: "
            + HOST + ":443\r\n\r\n").getBytes(StandardCharsets.US_ASCII);
    private static final byte[] OK = "HTTP/1.1 200 Connection Established\r\n\r\n"
            .getBytes(StandardCharsets.US_ASCII);
    private static final int MIB = 1 << 20;

    private static long remaining(long deadline) throws InterruptedException, TimeoutException {
        if (Thread.interrupted()) throw new InterruptedException();
        long n = deadline - System.nanoTime();
        if (n <= 0) throw new TimeoutException();
        return n;
    }

    static Result run(LocalProxy.Kernel kernel) throws Exception {
        if (kernel == null) throw new IOException("Native relay unavailable");
        long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(20);
        remaining(deadline);
        Inet4Address loop = (Inet4Address)InetAddress.getByAddress(new byte[]{127, 0, 0, 1});
        byte[] payload = new byte[MIB], received = new byte[MIB];
        new Random(42).nextBytes(payload);
        double[][] rates = new double[2][3];
        ExecutorService workers = Executors.newFixedThreadPool(2, r -> {
            Thread t = new Thread(r, "zRelay-comparison");
            t.setDaemon(true);
            return t;
        });
        try {
            // Warm up each path once, then alternate which runs first in each pair.
            for (int round = 0; round <= 3; round++) {
                for (int step = 0; step < 2; step++) {
                    int mode = (round + step) & 1;
                    remaining(deadline);
                    double speed = sample(loop, mode == 0 ? null : kernel, workers,
                            deadline, payload, received);
                    if (round > 0) rates[mode][round - 1] = speed;
                }
            }
            Arrays.sort(rates[0]);
            Arrays.sort(rates[1]);
            return new Result(rates[0][1], rates[1][1]);
        } finally {
            workers.shutdownNow();
            workers.awaitTermination(500, TimeUnit.MILLISECONDS);
        }
    }

    private static double sample(Inet4Address loop, LocalProxy.Kernel kernel,
            ExecutorService workers, long deadline, byte[] payload, byte[] received) throws Exception {
        try (ServerSocket origin = new ServerSocket(0, 1, loop);
             Socket remote = new Socket(Proxy.NO_PROXY);
             Socket client = new Socket(Proxy.NO_PROXY)) {
            origin.setSoTimeout(1000);
            remote.connect(new InetSocketAddress(loop, origin.getLocalPort()), 1000);
            client.bind(new InetSocketAddress(loop, 0));
            int sourcePort = client.getLocalPort();
            AtomicLong download = new AtomicLong();
            LocalProxy.Gate gate = new LocalProxy.Gate() {
                public boolean local(String ip) { return "127.0.0.1".equals(ip); }
                @Override public boolean local(String ip, int port) { return port == sourcePort && local(ip); }
                public boolean allowed(String ip) { return local(ip); }
                public boolean unmetered() { return true; }
                public LocalProxy.State status(String ip, boolean register) {
                    return local(ip) ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
                }
                public void bytes(String ip, long up, long down) { download.addAndGet(down); }
            };
            AtomicBoolean available = new AtomicBoolean(true);
            LocalProxy.Dialer dialer = (host, port) -> {
                if (!HOST.equals(host) || port != 443 || !available.compareAndSet(true, false))
                    throw new IOException("Unexpected test target");
                return remote; // No new socket in response to a client request.
            };
            try (Socket peer = origin.accept();
                 LocalProxy proxy = new LocalProxy(loop, 0, gate, dialer, false, true,
                         false, LocalProxy.MIN_SESSIONS, kernel)) {
                if (!remote.getLocalSocketAddress().equals(peer.getRemoteSocketAddress()))
                    throw new IOException("Unexpected test peer");
                client.connect(new InetSocketAddress(loop, proxy.port()), 1000);
                Future<Void> sender = workers.submit(() -> {
                    if (peer.getInputStream().read() != 42) throw new IOException("Bad trigger");
                    peer.getOutputStream().write(payload);
                    peer.shutdownOutput();
                    return null;
                });
                Future<Long> receiver = workers.submit(() -> {
                    DataInputStream in = new DataInputStream(client.getInputStream());
                    client.getOutputStream().write(REQUEST);
                    byte[] header = new byte[OK.length];
                    in.readFully(header);
                    if (!Arrays.equals(header, OK)) throw new IOException("CONNECT failed");
                    long start = System.nanoTime();
                    client.getOutputStream().write(42);
                    in.readFully(received);
                    long elapsed = System.nanoTime() - start;
                    if (in.read() != -1) throw new IOException("Extra data");
                    return elapsed;
                });
                long elapsed = receiver.get(remaining(deadline), TimeUnit.NANOSECONDS);
                sender.get(remaining(deadline), TimeUnit.NANOSECONDS);
                if (elapsed <= 0 || download.get() != MIB || !Arrays.equals(payload, received))
                    throw new IOException("Test transfer did not match");
                if (kernel != null && (proxy.kernelBytes() <= 0 || proxy.fallbacks() != 0))
                    throw new IOException("Native path not measured");
                return 1e9 / elapsed; // 1 MiB from trigger to last byte.
            }
        }
    }
}
