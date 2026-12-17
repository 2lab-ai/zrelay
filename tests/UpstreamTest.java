package ai.twolab.relay;

import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.SocketAddress;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import java.net.Inet6Address;
import java.net.InetAddress;
import java.util.Arrays;

public final class UpstreamTest {
    private static InetAddress ip(String literal) throws Exception {
        return InetAddress.getByName(literal);
    }

    private static void expect(InetAddress[] actual, InetAddress... expected) {
        if (!Arrays.equals(actual, expected)) throw new AssertionError("Unexpected routes "
                + Arrays.toString(actual) + " expected " + Arrays.toString(expected));
    }

    private static void check(boolean ok) {
        if (!ok) throw new AssertionError();
    }

    public static void main(String[] args) throws Exception {
        InetAddress a = ip("8.8.8.8"), b = ip("1.1.1.1"), c = ip("9.9.9.9");
        InetAddress a6 = ip("2606:4700:4700::1111"), b6 = ip("2001:4860:4860::8888");
        InetAddress local = ip("192.168.49.1");
        InetAddress translated = ip("64:ff9b::808:808");
        byte[] prefix = ip("64:ff9b::").getAddress();
        expect(Upstream.candidates(new InetAddress[]{local, null, a6, a6, b6, local, a, b, c}, null, 0),
                a6, a, b6, b, c);
        expect(Upstream.candidates(new InetAddress[]{a, b, c, a6}, null, 0), a, a6, b, c);
        expect(Upstream.candidates(new InetAddress[]{a, local, b, a}, null, 0), a, b);
        expect(Upstream.candidates(new InetAddress[]{local, ip("::1"), translated}, null, 0));
        expect(Upstream.candidates(new InetAddress[0], null, 0));
        expect(Upstream.candidates(new InetAddress[]{translated, a6, a, local}, prefix, 96),
                translated, a, a6);
        expect(Upstream.candidates(new InetAddress[]{translated}, ip("2606:4700::").getAddress(), 96));
        expect(Upstream.candidates(new InetAddress[]{translated}, prefix, 64));
        expect(Upstream.candidates(new InetAddress[]{translated, a}, new byte[4], 96), a);
        for (String embedded : new String[]{"127.0.0.1", "0.0.0.0", "10.1.2.3", "172.31.1.2",
                "192.168.49.1", "169.254.169.254", "100.64.1.1", "198.18.0.1", "224.0.0.1",
                "192.0.2.1", "255.255.255.255"}) {
            expect(Upstream.candidates(new InetAddress[]{ip("64:ff9b::" + embedded)}, prefix, 96));
        }
        byte[] global = ip("2606:4700:ab:cd::").getAddress();
        InetAddress safe = ip("2606:4700:ab:cd::808:808"), privateIp = ip("2606:4700:ab:cd::a00:1");
        check(NetworkPolicy.publicIP(privateIp));
        expect(Upstream.candidates(new InetAddress[]{safe, privateIp, a6}, global, 96), safe, a6);
        expect(Upstream.candidates(new InetAddress[]{safe, privateIp, a6}, global, 64), a6);
        expect(Upstream.candidates(new InetAddress[]{ip("fd00::808:808")}, ip("fd00::").getAddress(), 96));
        byte[] mapped = new byte[16];
        mapped[10] = mapped[11] = (byte) 255;
        Inet6Address mappedV6 = Inet6Address.getByAddress(null, mapped, -1);
        expect(Upstream.candidates(new InetAddress[]{mappedV6}, mapped, 96));
        check(Upstream.timeout(0, 1) == 0 && Upstream.timeout(-20, 2) == 0);
        check(Upstream.timeout(10000, 0) == 0 && Upstream.timeout(10000, 1) == 4500);
        check(Upstream.timeout(10000, 2) == 1500 && Upstream.timeout(4, 2) == 2);
        check(Upstream.timeout(10, 1) == 10 && Upstream.timeout(1, 50) == 1);
        connections(a6, a, b6);
        System.out.println("UpstreamTest PASS: native IP, DNS filtering, NAT64, family fallback and deadlines");
    }

    private static long now() { return TimeUnit.NANOSECONDS.toMillis(System.nanoTime()); }

    // No packets leave this test. Emulate the kernel unblocking connect on close.
    private static class Fake extends Socket {
        final CountDownLatch closed = new CountDownLatch(1);
        final CountDownLatch attempted = new CountDownLatch(1);
        final boolean stall;
        volatile InetAddress target;

        Fake(boolean stall) { this.stall = stall; }
        @Override public void setTcpNoDelay(boolean value) { check(value); }
        @Override public void close() { closed.countDown(); }
        @Override public boolean isClosed() { return closed.getCount() == 0; }
        @Override public void connect(SocketAddress endpoint, int ms) throws IOException {
            InetSocketAddress dst = (InetSocketAddress)endpoint;
            check(ms > 0 && dst.getPort() == 443);
            target = dst.getAddress();
            attempted.countDown();
            if (stall) {
                await(closed, ms);
                throw new IOException("stall");
            }
        }
    }

    private static boolean await(CountDownLatch latch, int ms) {
        try { return latch.await(ms, TimeUnit.MILLISECONDS); }
        catch (InterruptedException ex) { Thread.currentThread().interrupt(); return false; }
    }

    private static void connections(InetAddress v6, InetAddress v4, InetAddress other) throws Exception {
        InetAddress[] pair = {v6, v4};
        AtomicInteger opens = new AtomicInteger();
        try (Upstream.Connector c = new Upstream.Connector(UpstreamTest::now)) {
            Fake fast = new Fake(false);
            check(c.connect(pair, 443, now()+10000, () -> {
                check(opens.incrementAndGet()==1);
                return fast;
            }) == fast);
            check(!fast.isClosed() && v6.equals(fast.target));
            fast.close();

            Fake next = new Fake(false);
            check(c.connect(pair, 443, now()+10000, () -> {
                if (opens.incrementAndGet() == 2) throw new IOException("immediate");
                return next;
            }) == next);
            check(!next.isClosed() && v4.equals(next.target) && opens.get()==3);
            next.close();

            Fake old = new Fake(true), oldFallback = new Fake(false);
            long start = now();
            try {
                old.connect(new InetSocketAddress(v6,443),Upstream.timeout(10000,2));
                throw new AssertionError();
            } catch(IOException expected) {
                old.close();
                oldFallback.connect(new InetSocketAddress(v4,443), Upstream.timeout(8500,1));
            }
            long serial = now()-start;
            oldFallback.close();
            check(opens.get()==3);

            Fake slow = new Fake(true), winner = new Fake(false);
            start = now();
            check(c.connect(pair,443,start+10000, () -> opens.incrementAndGet()==4 ? slow : winner)==winner);
            long elapsed = now()-start;
            check(opens.get()==5 && slow.isClosed() && !winner.isClosed());
            check(v6.equals(slow.target) && v4.equals(winner.target));
            check(elapsed >= Upstream.Connector.DELAY_MS-1 && elapsed < serial);
            winner.close();
            System.out.println("Simulated first-address stall, immediate second TCP: serial " +
                    serial + " ms, raced " + elapsed + " ms");

            // The original TCP connection can win after the alternate starts.
            Fake backup = new Fake(true);
            Fake primary = new Fake(false) {
                @Override public void connect(SocketAddress e,int ms)throws IOException {
                    super.connect(e,ms);
                    check(await(backup.attempted,ms));
                }
            };
            check(c.connect(new InetAddress[]{v4, v6},443,now()+10000,
                    () -> opens.incrementAndGet()==6 ? primary : backup) == primary);
            check(!primary.isClosed() && backup.isClosed());
            primary.close();

            // Two failed attempts must not discard the next vetted address.
            Fake late = new Fake(false);
            Fake fail = new Fake(false) {
                @Override public void connect(SocketAddress e,int ms)throws IOException {
                    super.connect(e,ms);
                    throw new IOException("refused");
                }
            };
            Fake first = new Fake(false) {
                @Override public void connect(SocketAddress e,int ms)throws IOException {
                    super.connect(e,ms);
                    check(await(fail.closed,ms));
                    throw new IOException("refused");
                }
            };
            Fake[] order = {first, fail, late};
            AtomicInteger ids = new AtomicInteger();
            check(c.connect(new InetAddress[]{v6,v4,other},443,now()+10000,
                    () -> order[ids.getAndIncrement()]) == late);
            check(first.isClosed() && fail.isClosed() && !late.isClosed() && other.equals(late.target));
            late.close();
        }

        AtomicInteger clock = new AtomicInteger(0);
        try (Upstream.Connector c = new Upstream.Connector(clock::get)) {
            Fake expired = new Fake(false) {
                @Override public void connect(SocketAddress e,int ms)throws IOException {
                    super.connect(e,ms);
                    clock.set(100);
                }
            };
            check(c.connect(pair,443,100,()->expired)==null && expired.isClosed());
            check(c.connect(pair,443,100,()->{ throw new AssertionError(); })==null);
        }

        try (Upstream.Connector c = new Upstream.Connector(UpstreamTest::now)) {
            Fake one = new Fake(true), two = new Fake(true);
            AtomicReference<Socket> returned = new AtomicReference<>(one);
            AtomicInteger n = new AtomicInteger();
            Thread caller = new Thread(() -> returned.set(c.connect(pair,443,now()+10000,
                        () -> n.incrementAndGet()==1 ? one : two)));
            caller.start();
            check(await(two.attempted,3000));
            c.close();
            caller.join(2000);
            check(!caller.isAlive() && returned.get()==null && one.isClosed() && two.isClosed());
            check(c.connect(pair,443,now()+1000,()->{throw new AssertionError();})==null);
        }
    }
}
