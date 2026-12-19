package ai.twolab.relay;

import java.io.IOException;
import java.util.function.LongSupplier;
import java.util.function.Supplier;

/** Main-thread decisions for a single user-started sharing session. Times are elapsed realtime. */
final class LinkGuard {
    enum State { HEALTHY, ADDRESS_MISSING, QUERY_FAILED, GROUP_MISSING, CHANNEL_LOST,
                 LISTENER_CLOSED, OTHER_NETWORK, WIFI_OFF, PERMISSION_LOST }
    enum Decision { KEEP, CHECK, RESTORE, STOP }
    private int misses, absent;
    private long stableSince = -1;
    private int attempts;
    private boolean stopped;
    private int generation;

    int generation() { return generation; }
    boolean current(int token) { return !stopped && token == generation; }
    boolean checking() { return misses > 0; }
    long checkInterval(boolean hint) { return checking() || hint ? 1000L : 4000L; }

    // A late framework reply must not cause a zero-delay loop. Timers still
    // need their one-second elapsed-realtime sweep, including after sleep.
    long monitorDelay(boolean hint, long sinceCheck, boolean inFlight, boolean timed) {
        long delay = Math.max(0L, checkInterval(hint) - sinceCheck);
        if (delay == 0 && inFlight) return 1000L;
        return timed ? Math.min(delay, 1000L) : delay;
    }
    void stop() { stopped = true; ++generation; }
    void ready(long now) {
        misses = absent = 0;
        stableSince = now;
    }

    // Android can repeatedly hide group information when the screen turns off.
    // Missing metadata alone must never make us destroy a working P2P interface.
    // An explicit contradiction or permission error always takes precedence.
    static State combine(State endpoint, State group) {
        if (endpoint != State.HEALTHY && endpoint != State.ADDRESS_MISSING) return endpoint;
        if (group == State.HEALTHY || group == State.QUERY_FAILED) return endpoint;
        if (group == State.GROUP_MISSING && endpoint == State.HEALTHY) return endpoint;
        return group;
    }

    Decision observe(State state) {
        if (stopped) return Decision.STOP;
        switch (state) {
            case HEALTHY:
                misses = absent = 0;
                return Decision.KEEP;
            case OTHER_NETWORK:
            case WIFI_OFF:
            case PERMISSION_LOST:
                return Decision.STOP;
            case CHANNEL_LOST:
            case LISTENER_CLOSED:
                return Decision.RESTORE;
            default:
                // A missing group requires two independent framework replies. Other
                // failures get an initial observation and three one-second rechecks.
                absent = state == State.GROUP_MISSING ? absent + 1 : 0;
                ++misses;
                return absent >= 2 || misses >= 4 ? Decision.RESTORE : Decision.CHECK;
        }
    }

    // A failed attempt, including a new loss immediately after 'ready', must not
    // reset the retry budget. A minute of stability earns a fresh set of attempts.
    long beginRetry(long now, boolean enabled) {
        if (!enabled || stopped) return -1;
        if (stableSince >= 0 && now - stableSince >= 60_000L) attempts = 0;
        if (attempts >= 3) return -1;
        stableSince = -1;
        ++generation;
        misses = absent = 0;
        ++attempts;
        return attempts == 1 ? 1_000L : attempts == 2 ? 3_000L : 8_000L;
    }
    int attempts() { return attempts; }

    // The phone can lose its default network while the private Wi-Fi and
    // approvals are still valid. Only proxy workers wait, never the main thread.
    static final class DefaultRoute<N> {
        enum Event { NONE, LOST, CHANGED, AVAILABLE, BLOCKED, UNBLOCKED }
        interface Open<N,T> { T open(N network) throws IOException; }
        private final LongSupplier clock;
        private final Supplier<N> active;
        private volatile long revision;
        private volatile boolean closed;
        private N announced;
        private boolean lost;
        private volatile N restricted;

        DefaultRoute(LongSupplier clock, Supplier<N> active) {
            this.clock = clock;
            this.active = active;
        }

        synchronized Event available(N network) {
            if (closed || network.equals(announced)) return Event.NONE;
            boolean changed = announced != null;
            announced = network;
            restricted = null;
            signal();
            if (lost) {
                lost = false;
                return Event.AVAILABLE;
            }
            return changed ? Event.CHANGED : Event.NONE;
        }

        synchronized Event lost(N network) {
            if (closed || !network.equals(announced)) return Event.NONE;
            announced = null;
            restricted = null;
            lost = true;
            signal();
            return Event.LOST;
        }

        synchronized Event blocked(N network, boolean value) {
            if (closed || !network.equals(announced)) return Event.NONE;
            boolean changed = blocked() != value;
            restricted = value ? network : null;
            signal();
            if (!changed) return Event.NONE;
            return value ? Event.BLOCKED : Event.UNBLOCKED;
        }

        boolean blocked() { return restricted != null; }

        synchronized void signal() {
            ++revision;
            notifyAll();
        }

        synchronized void close() {
            closed = true;
            announced = null;
            restricted = null;
            signal();
        }

        private boolean cancelled() { return closed || Thread.currentThread().isInterrupted(); }

        // Callbacks can arrive before capabilities settle, or belong to the
        // previous network. Never bind to a cached handle or select a fallback
        // outside Android's current default (which may be a VPN).
        private N select(long until) {
            while (!cancelled()) {
                long before = revision;
                N network = active.get();
                if (network != null && !network.equals(restricted)) return network;
                synchronized (this) {
                    long left = until - clock.getAsLong();
                    if (left <= 0 || closed) return null;
                    if (before != revision) continue;
                    try { wait(left); }
                    catch (InterruptedException stop) {
                        Thread.currentThread().interrupt();
                        return null;
                    }
                }
            }
            return null;
        }

        // One shared grace period, only when a route is missing. Retry setup
        // once on a different default, before sending any packet or payload.
        <T> T open(long deadline, Open<N,T> attempt) throws IOException {
            long until = Math.min(deadline, clock.getAsLong() + 1500L);
            N first = select(until);
            if (first == null || cancelled() || clock.getAsLong() >= deadline) return null;
            try { return attempt.open(first); }
            catch (IOException failure) {
                if (cancelled() || clock.getAsLong() >= deadline) throw failure;
                N next = select(until);
                if (next == null || next.equals(first) || cancelled() || clock.getAsLong() >= deadline)
                    throw failure;
                return attempt.open(next);
            }
        }
    }
}
