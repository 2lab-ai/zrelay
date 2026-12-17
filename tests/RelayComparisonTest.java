package ai.twolab.relay;

import java.io.IOException;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

/** Run the real comparison with a stream-backed kernel double for the desktop JVM. */
public final class RelayComparisonTest {
    private static void check(boolean ok) {
        if (!ok) throw new AssertionError();
    }

    private static LocalProxy.Kernel copy(AtomicInteger opens, boolean corrupt) {
        return (source, sink) -> {
            check(source.getInetAddress().isLoopbackAddress() && sink.getInetAddress().isLoopbackAddress());
            opens.incrementAndGet();
            return new LocalProxy.Pipe() {
                private final byte[] buffer = new byte[32768];
                public int move() throws IOException {
                    int n = source.getInputStream().read(buffer);
                    if (n < 0) return 0;
                    if (corrupt) buffer[0] ^= 1;
                    sink.getOutputStream().write(buffer, 0, n);
                    return n;
                }
                public void cancel() {}
                public void close() {}
            };
        };
    }

    private static void reject(LocalProxy.Kernel kernel) throws Exception {
        try {
            RelayComparison.run(kernel);
            throw new AssertionError("Invalid measurement accepted");
        } catch (IOException expected) {}
    }

    private static void cancel() throws Exception {
        CountDownLatch started = new CountDownLatch(1), released = new CountDownLatch(1);
        AtomicReference<Throwable> failure = new AtomicReference<>();
        Thread task = new Thread(() -> {
            try {
                RelayComparison.run((source, sink) -> new LocalProxy.Pipe() {
                    public int move() throws IOException {
                        started.countDown();
                        try { released.await(); }
                        catch (InterruptedException e) { throw new IOException(e); }
                        return -2;
                    }
                    public void cancel() { released.countDown(); }
                    public void close() {}
                });
            } catch (Throwable ex) { failure.set(ex); }
        });
        task.setDaemon(true);
        task.start();
        try {
            check(started.await(5, TimeUnit.SECONDS));
            task.interrupt();
            task.join(3000);
            check(!task.isAlive() && failure.get() instanceof InterruptedException && released.getCount() == 0);
        } finally {
            released.countDown();
        }
    }

    public static void main(String[] args) throws Exception {
        AtomicInteger opens = new AtomicInteger();
        RelayComparison.Result r = RelayComparison.run(copy(opens, false));
        check(opens.get() == 4 && r.standard > 0 && r.splice > 0);
        reject(null);
        reject((source, sink) -> null);
        reject(copy(opens, true));
        cancel();
        System.out.println("RelayComparison PASS: paired loopback, corruption, fallback, interrupted cleanup");
    }
}
