package ai.twolab.relay;

import java.security.SecureRandom;
import java.util.Locale;

/** Separate from authorization. Only the open phone dialog can arm a comparison. */
final class ApprovalCode {
    private static final long PERIOD = 30_000L;
    private final NetworkPolicy.Clock clock;
    private final SecureRandom random = new SecureRandom();
    private long opened, window, budgetStart;
    private int attempts;
    private String current, previous;

    ApprovalCode(NetworkPolicy.Clock clock) { this.clock = clock; }

    synchronized void start() {
        stop();
        opened = window = clock.now();
        current = next(null);
    }
    synchronized void stop() { current = previous = null; }

    private String next(String exclude) {
        String value;
        do { value = String.format(Locale.ROOT, "%06d", random.nextInt(1_000_000)); }
        while (value.equals(exclude));
        return value;
    }

    private void rotate() {
        long now = clock.now();
        if (current == null) return;
        if (now < window || now - opened >= 180_000) { stop(); return; }
        long steps = (now - window) / PERIOD;
        if (steps > 0) {
            previous = steps == 1 ? current : null;
            current = next(current);
            window += PERIOD * steps;
        }
    }

    synchronized String display() { rotate(); return current; }
    synchronized long remaining() {
        rotate();
        return current == null ? 0 : Math.max(0, (window + PERIOD - clock.now() + 999) / 1000);
    }
    synchronized String[] choices() {
        rotate();
        if (current == null) return new String[0];
        return previous == null ? new String[]{current} : new String[]{current, previous};
    }
    synchronized boolean claim(String value) {
        rotate();
        if (value == null || (!value.equals(current) && !value.equals(previous))) return false;
        stop();
        return true;
    }
    synchronized boolean allowAttempt() {
        rotate();
        if (current == null) return false;
        long now = clock.now();
        if (attempts == 0 || now - budgetStart >= 60_000L) {
            budgetStart = now;
            attempts = 0;
        }
        if (attempts >= 5) return false;
        attempts++;
        return true;
    }
}
