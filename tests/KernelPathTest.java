package ai.twolab.relay;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Random;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;

/** Real loopback TCP with an injectable pipe to exercise failure edges deterministically. */
public final class KernelPathTest {
    static final Inet4Address LOOP;
    static {
        try { LOOP = (Inet4Address)InetAddress.getByName("127.0.0.1"); }
        catch (IOException e) { throw new ExceptionInInitializerError(e); }
    }
    static final String REQUEST = "CONNECT local.invalid:443 HTTP/1.1\r\nHost: local.invalid:443\r\n\r\n";
    static final String OK = "HTTP/1.1 200 Connection Established\r\n\r\n";
    enum Mode { NORMAL, SERVER_FIN, DISABLED, QUOTA, NO_FDS, UNSUPPORTED, DRAIN, CANCEL, CANCEL_AFTER_FIN }
    static void check(boolean v) { if (!v) throw new AssertionError(); }

    static void one(Mode mode) throws Exception {
        boolean cancel = mode == Mode.CANCEL || mode == Mode.CANCEL_AFTER_FIN;
        AtomicLong up = new AtomicLong(), down = new AtomicLong(), moved = new AtomicLong();
        AtomicInteger opened = new AtomicInteger(), closed = new AtomicInteger();
        CountDownLatch blocked = new CountDownLatch(1), cancelled = new CountDownLatch(1);
        AtomicBoolean approved = new AtomicBoolean(true);
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            public boolean local(String ip) { return "127.0.0.1".equals(ip); }
            public boolean allowed(String ip) { return local(ip) && approved.get(); }
            public boolean unmetered() { return mode != Mode.QUOTA; }
            public LocalProxy.State status(String ip, boolean register) {
                return allowed(ip) ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
            }
            public void bytes(String ip, long a, long b) { up.addAndGet(a); down.addAndGet(b); }
        };
        LocalProxy.Kernel kernel = (src, dst) -> {
            if (mode == Mode.NO_FDS) throw new IOException("No pipe");
            opened.incrementAndGet();
            return new LocalProxy.Pipe() {
                final byte[] buf = new byte[1031];
                public int move() throws IOException {
                    if (mode == Mode.UNSUPPORTED) return -1;
                    if (cancel) {
                        blocked.countDown();
                        try { check(cancelled.await(3, TimeUnit.SECONDS)); }
                        catch (InterruptedException e) { throw new IOException(e); }
                        return -2;
                    }
                    int n = src.getInputStream().read(buf);
                    if (n == -1) return 0;
                    dst.getOutputStream().write(buf, 0, n);
                    if (mode == Mode.DRAIN) return -(100+n);
                    moved.addAndGet(n);
                    return n;
                }
                public void cancel() { cancelled.countDown(); }
                public void close() { closed.incrementAndGet(); }
            };
        };
        byte[] a = new byte[196641], b = new byte[155555];
        new Random(1).nextBytes(a);
        new Random(2).nextBytes(b);
        try (ServerSocket origin = new ServerSocket(0, 1, LOOP);
             LocalProxy proxy = new LocalProxy(LOOP, 0, gate, (name, port) -> {
                 check("local.invalid".equals(name) && port==443);
                 return new Socket(LOOP, origin.getLocalPort());
             }, true, true, false, 16, mode == Mode.DISABLED ? null : kernel);
             Socket client = new Socket(LOOP, proxy.port())) {
            client.setSoTimeout(4000);
            origin.setSoTimeout(4000);
            byte[] first = REQUEST.getBytes(StandardCharsets.US_ASCII);
            byte[] combined = Arrays.copyOf(first,first.length+700);
            System.arraycopy(a,0,combined,first.length,700);
            client.getOutputStream().write(combined);
            try (Socket dst = origin.accept()) {
                dst.setSoTimeout(4000);
                expect(client,OK.getBytes(StandardCharsets.US_ASCII));
                if (cancel) {
                    if (mode == Mode.CANCEL_AFTER_FIN) {
                        client.shutdownOutput();
                        expect(dst,Arrays.copyOf(a,700));
                        check(dst.getInputStream().read()==-1);
                    }
                    dst.getOutputStream().write(b,0,65536);
                    check(blocked.await(3, TimeUnit.SECONDS));
                    approved.set(false);
                    proxy.disconnect("127.0.0.1");
                    check(cancelled.await(1,TimeUnit.SECONDS));
                } else {
                    if (mode != Mode.SERVER_FIN) {
                        client.getOutputStream().write(a,700,a.length-700);
                        client.shutdownOutput();
                        expect(dst,a);
                    }
                    dst.getOutputStream().write(b);
                    dst.shutdownOutput();
                    expect(client,b);
                    check(client.getInputStream().read()==-1);
                    if (mode == Mode.SERVER_FIN) {
                        client.getOutputStream().write(a,700,a.length-700);
                        client.shutdownOutput();
                        expect(dst,a);
                    }
                    // The peer can read the final write before the pump accounts
                    // for it. FIN follows the last counter update in each direction.
                    check(dst.getInputStream().read()==-1);
                    check(up.get()==a.length && down.get()==b.length);
                    check(proxy.kernelBytes()==moved.get());
                    if (mode == Mode.NORMAL || mode == Mode.SERVER_FIN) check(moved.get() > 0 && moved.get() <= b.length && opened.get() == 1); // Uploads keep the pace.
                    else check(moved.get() == 0);
                    if (mode == Mode.QUOTA || mode == Mode.DISABLED) check(opened.get()==0);
                    boolean fallback = mode == Mode.DRAIN || mode == Mode.UNSUPPORTED || mode == Mode.NO_FDS;
                    check(proxy.fallbacks()==(fallback ? 1 : 0));
                }
                for (int i=0; i<100 && closed.get()<opened.get(); i++) Thread.sleep(5);
                check(closed.get()==opened.get());
            }
        }
    }

    static void expect(Socket socket, byte[] expected) throws IOException {
        byte[] got = new byte[expected.length];
        new DataInputStream(socket.getInputStream()).readFully(got);
        check(Arrays.equals(got, expected));
    }

    public static void main(String[] argv) throws Exception {
        for (Mode mode : Mode.values()) one(mode);
        System.out.println("KernelPathTest PASS: duplex, prefetched bytes, EOF, quota, fallback, cancellation and accounting");
    }
}
