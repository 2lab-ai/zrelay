package ai.twolab.relay;

import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** Holds the Wi-Fi lock only while an approved laptop uses All apps. No Android dependencies. */
final class SteadyLink {
    interface Lock {
        void acquire();
        void release();
    }

    /** A connected laptop that moves no data for this long lets the lock go until its next traffic. */
    static final long QUIET = 10 * 60_000L;
    static final long RECHECK = 15_000L;

    // Android 14 grants a high performance request as low latency, which needs the app on the
    // screen. Earlier versions keep high performance while the screen is off.
    static boolean lowLatency(int sdk) { return sdk >= 34; }

    private final Lock lock;
    private final Map<String, long[]> laptops = new HashMap<>();
    private boolean held, ended;

    SteadyLink(Lock lock) { this.lock = lock; }

    boolean held() { return held; }

    /** Returns true while a laptop is approved, so the caller knows whether to look again. */
    boolean update(boolean enabled, List<NetworkPolicy.Client> clients, long now) {
        if (ended) return false;
        boolean used = false;
        Set<String> seen = new HashSet<>();
        if (enabled) for (NetworkPolicy.Client client : clients) {
            if (client.scope != NetworkPolicy.Scope.FULL || !HomeState.connected(client)) continue;
            seen.add(client.ip);
            long bytes = client.rx + client.tx;
            long[] last = laptops.get(client.ip);
            if (last == null || last[0] != bytes || last[1] != client.requestId)
                laptops.put(client.ip, last = new long[]{bytes, client.requestId, now});
            if (now - last[2] < QUIET) used = true;
        }
        laptops.keySet().retainAll(seen);
        hold(used);
        return !seen.isEmpty();
    }

    /** Stopping and failing both end here. A closed link never takes the lock again. */
    void end() {
        ended = true;
        laptops.clear();
        hold(false);
    }

    private void hold(boolean want) {
        if (want == held) return;
        held = want;
        if (want) lock.acquire();
        else lock.release();
    }
}
