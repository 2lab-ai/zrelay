package ai.twolab.relay;

/** One user start, held only while the activity is alive or changing configuration. */
final class WifiHandoff {
    enum Link { FREE, CONNECTED, OFF, UNKNOWN }
    enum Action { NONE, OPEN_SETTINGS, RETRY, STOP, START }
    private enum Stage { IDLE, PERMISSION, CHECK, SETTINGS, VERIFY }
    private Stage stage = Stage.IDLE;
    private long revision, expires, verifyUntil;

    // A VPN can also report its underlying Wi-Fi transport. A Direct group isn't a station.
    static boolean station(boolean wifi, boolean vpn, boolean direct) {
        return wifi && !vpn && !direct;
    }

    boolean pending() { return stage != Stage.IDLE; }
    boolean checking() { return stage == Stage.CHECK || stage == Stage.VERIFY; }
    void cancel() { stage = Stage.IDLE; }

    void begin(long revision, boolean granted, long now) {
        this.revision = revision;
        expires = now + 300_000L;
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
