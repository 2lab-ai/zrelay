package ai.twolab.relay;

import java.io.Closeable;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.ScheduledThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.function.LongSupplier;
import java.net.Inet6Address;
import java.net.InetAddress;
import java.util.ArrayDeque;
import java.util.Arrays;
import java.util.LinkedHashSet;
import java.util.Set;

/** Choose public endpoints from a single Android Network's DNS result and link properties. */
final class Upstream {
    private Upstream() {}

    private static final byte[] WELL_KNOWN =
            {0, 0x64, (byte) 0xff, (byte) 0x9b, 0, 0, 0, 0, 0, 0, 0, 0};

    static InetAddress[] candidates(InetAddress[] resolved, byte[] nat64Prefix, int prefixLength)
            throws IOException {
        Set<InetAddress> accepted = new LinkedHashSet<>();
        for (InetAddress address : resolved) {
            if (address != null && permitted(address, nat64Prefix, prefixLength)) accepted.add(address);
        }
        // Preserve resolver preference within each family, while giving the other family
        // a chance on failure or a stall. Dial these exact vetted addresses.
        ArrayDeque<InetAddress> v4 = new ArrayDeque<>(), v6 = new ArrayDeque<>();
        for (InetAddress address : accepted) {
            (address instanceof Inet6Address ? v6 : v4).addLast(address);
        }
        InetAddress[] result = accepted.toArray(new InetAddress[0]);
        boolean preferV6 = result.length > 0 && result[0] instanceof Inet6Address;
        for (int i = 0; i < result.length; i++) {
            boolean useV6 = v4.isEmpty() || (preferV6 && !v6.isEmpty());
            result[i] = (useV6 ? v6 : v4).removeFirst();
            preferV6 = !useV6;
        }
        return result;
    }

    private static boolean permitted(InetAddress ip, byte[] prefix, int length) throws IOException {
        if (!(ip instanceof Inet6Address)) return NetworkPolicy.publicIP(ip);
        if (((Inet6Address) ip).getScopeId() != 0) return false;
        if (prefix == null) return NetworkPolicy.publicIP(ip);
        if (prefix.length != 16 || length < 1 || length > 128) return false;
        byte[] bytes = ip.getAddress();
        for (int bit = 0; bit < length; bit += 8) {
            int mask = 0xff << Math.max(0, bit + 8 - length);
            if (((prefix[bit / 8] ^ bytes[bit / 8]) & mask) != 0) return NetworkPolicy.publicIP(ip);
        }
        // The advertised prefix can itself be in global unicast space. A matching
        // translated address must never fall back to native IPv6 validation.
        if (length != 96) return false;
        if (!NetworkPolicy.publicIP(ip) && !Arrays.equals(WELL_KNOWN, Arrays.copyOf(bytes, 12)))
            return false;
        return NetworkPolicy.publicIP(InetAddress.getByAddress(Arrays.copyOfRange(bytes, 12, 16)));
    }

    /** Milliseconds to spend on this address, including room for a fallback where possible. */
    static int timeout(long remainingMillis, int candidatesLeft) {
        if (remainingMillis <= 0 || candidatesLeft <= 0) return 0;
        if (candidatesLeft == 1) return (int) Math.min(remainingMillis, 4500);
        return (int) Math.min(1500, Math.max(1, remainingMillis / Math.min(candidatesLeft, 6)));
    }

    interface Open { Socket socket() throws IOException; }

    /** The caller dials the preferred address. A stalled TCP handshake may start
     * one alternate-family handshake. Neither side sends application data. */
    static final class Connector implements Closeable {
        static final int DELAY_MS = 225;
        private final LongSupplier clock;
        private final ScheduledThreadPoolExecutor workers = new ScheduledThreadPoolExecutor(4, r -> {
            Thread t = new Thread(null, r, "zRelay-fallback", 256 * 1024L);
            t.setDaemon(true);
            return t;
        });
        private final Set<Pair> active = ConcurrentHashMap.newKeySet();
        private volatile boolean stopped;

        Connector(LongSupplier clock) {
            this.clock = clock;
            // One timer per active forward at most. Remove fast-path timers immediately.
            workers.setRemoveOnCancelPolicy(true);
            workers.setKeepAliveTime(15, TimeUnit.SECONDS);
            workers.allowCoreThreadTimeOut(true);
        }

        Socket connect(InetAddress[] vetted, int port, long until, Open factory) {
            for (int i = 0; i < vetted.length && !stopped && !Thread.currentThread().isInterrupted();) {
                int budget = timeout(until - clock.getAsLong(), vetted.length - i);
                if (budget == 0) break;
                Pair pair = new Pair(vetted, i, port, until, factory);
                active.add(pair);
                ScheduledFuture<?> timer = null;
                try {
                    if (stopped) break;
                    if (budget > DELAY_MS && i + 1 < vetted.length &&
                            (vetted[i] instanceof Inet6Address) != (vetted[i + 1] instanceof Inet6Address)) {
                        timer = workers.schedule(pair::alternate, DELAY_MS, TimeUnit.MILLISECONDS);
                    }
                    pair.attempt(0);
                    Socket result = pair.take();
                    if (result != null) return result;
                    // An immediate failure or busy worker pool never consumes the next address.
                    i += pair.started ? 2 : 1;
                } catch (RejectedExecutionException closed) {
                    break;
                } catch (InterruptedException interrupted) {
                    Thread.currentThread().interrupt();
                    break;
                } finally {
                    if (timer != null) timer.cancel(false);
                    pair.cancel();
                    active.remove(pair);
                }
            }
            return null;
        }

        @Override public void close() {
            stopped = true;
            workers.shutdownNow();
            for (Pair pair : active) pair.cancel();
        }

        private static void discard(Socket socket) {
            if (socket != null) try { socket.close(); } catch (IOException | RuntimeException ignored) {}
        }

        private final class Pair {
            final InetAddress[] ips;
            final int first, port;
            final long deadline;
            final Open factory;
            final Socket[] pending = new Socket[2];
            boolean started, finished, done;
            Socket winner;

            Pair(InetAddress[] ips, int first, int port, long deadline, Open factory) {
                this.ips = ips;
                this.first = first;
                this.port = port;
                this.deadline = deadline;
                this.factory = factory;
            }

            private boolean live() {
                return !done && !stopped && winner == null && clock.getAsLong() < deadline;
            }

            void alternate() {
                synchronized (this) {
                    if (!live()) return;
                    started = true;
                }
                try { attempt(1); }
                finally {
                    synchronized (this) { finished = true; notifyAll(); }
                }
            }

            void attempt(int slot) {
                Socket s = null, loser = null;
                try {
                    synchronized (this) { if (!live()) return; }
                    s = factory.socket();
                    synchronized (this) {
                        if (!live()) return;
                        pending[slot] = s;
                    }
                    s.setTcpNoDelay(true);
                    int i = first + slot;
                    int ms = timeout(deadline - clock.getAsLong(), ips.length - i);
                    if (ms == 0) return;
                    s.connect(new InetSocketAddress(ips[i], port), ms);
                    synchronized (this) {
                        if (!live() || Thread.currentThread().isInterrupted()) return;
                        pending[slot] = null;
                        winner = s;
                        s = null;
                        loser = pending[1 - slot];
                        pending[1 - slot] = null;
                    }
                } catch (IOException | RuntimeException failed) {
                    // Failed attempts fall through to the next vetted candidate.
                } finally {
                    synchronized (this) { pending[slot] = null; }
                    discard(s);
                    // close() interrupts the other thread's blocking connect().
                    discard(loser);
                }
            }

            synchronized Socket take() throws InterruptedException {
                // The preferred address failed while its alternate was already connecting.
                while (started && !finished && live()) {
                    long ms = deadline - clock.getAsLong();
                    if (ms <= 0) break;
                    wait(ms);
                }
                done = true;
                if (stopped || Thread.currentThread().isInterrupted() || clock.getAsLong() >= deadline)
                    return null;
                Socket result = winner;
                winner = null; // sole transfer of ownership to LocalProxy
                return result;
            }

            void cancel() {
                Socket a, b, w;
                synchronized (this) {
                    done = true;
                    a = pending[0]; b = pending[1]; w = winner;
                    pending[0] = pending[1] = winner = null;
                    notifyAll();
                }
                discard(a);
                discard(b);
                discard(w);
            }
        }
    }
}
