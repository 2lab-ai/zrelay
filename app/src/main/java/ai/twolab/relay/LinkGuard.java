package ai.twolab.relay;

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
}
