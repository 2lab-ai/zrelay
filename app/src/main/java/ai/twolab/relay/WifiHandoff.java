package ai.twolab.relay;

/** One user start, held only while the activity is alive or changing configuration. */
final class WifiHandoff {
    enum Link { FREE, CONNECTED, OFF, UNKNOWN }
    enum Action { NONE, OPEN_SETTINGS, RETRY, STOP, START }
    enum Follow { WAIT, CONTINUE, RETURN, TELL }
    private enum Stage { IDLE, PERMISSION, CHECK, SETTINGS, VERIFY }
    private Stage stage = Stage.IDLE;
    private long revision, expires, verifyUntil;
    private int freeReads;

    // A VPN can also report its underlying Wi-Fi transport. A Direct group isn't a station.
    static boolean station(boolean wifi, boolean vpn, boolean direct) {
        return wifi && !vpn && !direct;
    }

    boolean pending() { return stage != Stage.IDLE; }
    boolean checking() { return stage == Stage.CHECK || stage == Stage.VERIFY; }
    /** The Wi-Fi settings are open, or a person came back without a change. A permission dialog does not count. */
    boolean leaving() { return stage == Stage.SETTINGS; }
    boolean expired(long now) { return pending() && now >= expires; }
    void cancel() { stage = Stage.IDLE; }

    /** Reads in a row without another network. One alone can be a network that is only changing. */
    int free(Link link) {
        freeReads = leaving() && link == Link.FREE ? freeReads + 1 : 0;
        return freeReads;
    }

    /**
     * The next move while Android's Wi-Fi settings are open. The way back closes every screen above the home
     * screen, so it waits for another zRelay screen, which may hold unsaved changes.
     */
    Follow follow(Link link, boolean home, boolean others) {
        int free = free(link);
        if (home) return free >= 2 ? Follow.CONTINUE : Follow.WAIT;
        if (others) {
            freeReads = Math.min(free, 1);
            return Follow.WAIT;
        }
        return free == 2 ? Follow.RETURN : free == 5 ? Follow.TELL : Follow.WAIT;
    }

    void begin(long revision, boolean granted, long now) {
        this.revision = revision;
        expires = now + 300_000L;
        freeReads = 0;
        stage = granted ? Stage.CHECK : Stage.PERMISSION;
    }

    void permissionResult(boolean granted) {
        if (stage == Stage.PERMISSION) stage = granted ? Stage.CHECK : Stage.IDLE;
    }

    void returned(long now) {
        if (stage != Stage.SETTINGS) return;
        stage = Stage.VERIFY;
        // Settings can finish before the network state reflects the disconnection.
        verifyUntil = now + 1500L;
    }

    Action check(Link link, long revision, boolean allowed, long now) {
        if (!checking()) return Action.NONE;
        if (!allowed || revision != this.revision || now >= expires || link == Link.UNKNOWN) {
            cancel();
            return Action.STOP;
        }
        if (stage == Stage.VERIFY && now >= verifyUntil) {
            cancel();
            return Action.STOP;
        }
        if (link == Link.FREE) {
            cancel();
            return Action.START;
        }
        if (stage == Stage.VERIFY) return Action.RETRY;
        stage = Stage.SETTINGS;
        return Action.OPEN_SETTINGS;
    }
}
