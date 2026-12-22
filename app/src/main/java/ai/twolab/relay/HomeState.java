package ai.twolab.relay;

import java.util.ArrayList;
import java.util.List;
import java.util.Set;

/** What the screens show, and in which order. No Android dependencies. */
final class HomeState {
    private HomeState() {}

    enum Phase { OFF, WIFI_SETTINGS, STARTING, SHARING }
    enum Top { NOTHING, REQUEST, TROUBLE }
    enum Stage { WAITING, JOINED, ASKING, CONNECTED }

    static Phase phase(boolean running, boolean ready, boolean leavingForSettings, boolean starting) {
        if (ready) return Phase.SHARING;
        if (running) return Phase.STARTING;
        return leavingForSettings ? Phase.WIFI_SETTINGS : starting ? Phase.STARTING : Phase.OFF;
    }

    /** The oldest request comes first, so a later one never moves under a finger about to tap Allow. */
    static NetworkPolicy.Client request(List<NetworkPolicy.Client> clients) {
        NetworkPolicy.Client first = null;
        for (NetworkPolicy.Client client : clients)
            if (client.needsApproval() && (first == null || client.requestId < first.requestId)) first = client;
        return first;
    }

    static int waiting(List<NetworkPolicy.Client> clients) {
        int count = 0;
        for (NetworkPolicy.Client client : clients) if (client.needsApproval()) count++;
        return count;
    }

    static boolean connected(NetworkPolicy.Client client) {
        return client.state == NetworkPolicy.ALLOWED && !client.needsApproval();
    }

    static int connected(List<NetworkPolicy.Client> clients) {
        int count = 0;
        for (NetworkPolicy.Client client : clients) if (connected(client)) count++;
        return count;
    }

    /** Problems on the live path, the one that stops everything first. */
    static List<Trouble> troubles(boolean quotaUsed, boolean checking, boolean offline, boolean discoveryFailed) {
        List<Trouble> found = new ArrayList<>();
        if (quotaUsed) found.add(Trouble.QUOTA);
        if (checking) found.add(Trouble.CHECKING);
        if (offline) found.add(Trouble.NO_INTERNET);
        if (discoveryFailed) found.add(Trouble.DISCOVERY);
        return found;
    }

    /** A request takes the top unless the used-up limit would refuse the approval anyway. */
    static Top top(boolean request, List<Trouble> troubles) {
        if (request && !troubles.contains(Trouble.QUOTA)) return Top.REQUEST;
        return troubles.isEmpty() ? Top.NOTHING : Top.TROUBLE;
    }

    static boolean mayAllow(List<Trouble> troubles) {
        return !troubles.contains(Trouble.QUOTA) && !troubles.contains(Trouble.CHECKING);
    }

    /**
     * Progress of the device being added. The caller passes the approvals that existed when the
     * screen opened. A joined count below zero means that Android does not report it.
     */
    static Stage stage(List<NetworkPolicy.Client> clients, Set<Long> before, int joined, int joinedBefore) {
        if (request(clients) != null) return Stage.ASKING;
        int known = 0;
        for (NetworkPolicy.Client client : clients) {
            if (connected(client) && !before.contains(client.requestId)) return Stage.CONNECTED;
            if (client.state != NetworkPolicy.DENIED) known++;
        }
        return joined >= 0 && joined > Math.max(joinedBefore, known) ? Stage.JOINED : Stage.WAITING;
    }

    /** Ignore taps for a moment after another request takes the same place on the screen. */
    static final class TapGuard {
        static final long SETTLE = 700;
        private String shown = "";
        private long since;

        void show(String request, long now) {
            if (request.equals(shown)) return;
            shown = request;
            since = now;
        }

        boolean ready(String request, long now) { return request.equals(shown) && now - since >= SETTLE; }
    }

    /** Bytes per second for one device, smoothed over a few samples. */
    static final class Speed {
        private long rx = -1, tx, at;
        private double down, up;

        void sample(long received, long sent, long now) {
            if (rx < 0 || received < rx || sent < tx) {
                rx = received;
                tx = sent;
                at = now;
                down = up = 0;
                return;
            }
            long elapsed = now - at;
            if (elapsed < 400) return;
            double weight = Math.min(1, elapsed / 2400d);
            down += weight * ((received - rx) * 1000d / elapsed - down);
            up += weight * ((sent - tx) * 1000d / elapsed - up);
            // A finished transfer reads as zero instead of a long tail of single bytes.
            if (down < 50) down = 0;
            if (up < 50) up = 0;
            rx = received;
            tx = sent;
            at = now;
        }

        long down() { return Math.round(down); }
        long up() { return Math.round(up); }
    }
}
