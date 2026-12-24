package ai.twolab.relay;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.PriorityQueue;
import java.util.Random;

/** Uploads of a laptop over an emulated Wi-Fi, in virtual time. */
public final class CreditTunerTest {
    private static final long MS = 1_000_000, SECOND = 1000 * MS;
    private static final int CREDIT = MuxProtocol.CREDIT, PIECE = MuxProtocol.TCP_SIZE;

    /** Every upload shares one line in the Wi-Fi with the answers to questions. */
    private static final class Wifi {
        final Random random;
        final CreditTuner tuner = new CreditTuner();
        final boolean fixed;                    // the credit of a version without the tuner
        final PriorityQueue<Event> later = new PriorityQueue<>();
        final List<Upload> uploads = new ArrayList<>();
        long now = 1000 * SECOND, trip, busy, last, drawn, extra, order;
        double rate, shake;                     // bytes per second, and the mean of a delay that changes every 200 ms
        long taken;
        List<Long> lines = new ArrayList<>();

        Wifi(boolean fixed, long trip, double rate, long seed) {
            this.fixed = fixed;
            this.trip = trip;
            this.rate = rate;
            random = new Random(seed);
            tuner.join();
        }

        final class Event implements Comparable<Event> {
            final long at, id = order++;
            final Runnable what;
            Event(long at, Runnable what) { this.at = at; this.what = what; }
            @Override public int compareTo(Event e) { return at != e.at ? Long.compare(at, e.at) : Long.compare(id, e.id); }
        }

        final class Upload {
            final CreditTuner.Flow flow = new CreditTuner.Flow();
            int credit = CREDIT, open = CREDIT; // of the laptop, and as the phone knows it
            double slow;                        // bytes per second of the app, or zero
            double ready;

            void send() {
                while (credit > 0) {
                    int n = Math.min(credit, PIECE);
                    if (slow > 0) {
                        if (ready < 1000) return;
                        n = (int) Math.min(n, ready);
                        ready -= n;
                    }
                    credit -= n;
                    int size = n;
                    pass(n, () -> arrive(size));
                }
            }

            void arrive(int n) {
                taken += n;
                open -= n;
                int window = CREDIT;
                if (!fixed) {
                    int ask = tuner.arrive(now, n, flow);
                    if (ask != 0) later.add(new Event(now + trip / 2, () -> pass(9, () -> tuner.answer(now, ask))));
                    window = tuner.window(now, flow);
                }
                int more = window - open;
                if (more <= 0 || !fixed && more < window / 4) return;
                open += more;
                later.add(new Event(now + trip / 2, () -> { credit += more; send(); }));
            }
        }

        Upload upload() {
            Upload u = new Upload();
            uploads.add(u);
            return u;
        }

        void pass(int n, Runnable arrives) {
            if (now - drawn > 200 * MS) {
                drawn = now;
                extra = (long) (-Math.log(1 - random.nextDouble()) * shake);
            }
            busy = Math.max(busy, now) + (long) (n / rate * SECOND);
            last = Math.max(last, busy + trip / 2 + extra);
            later.add(new Event(last, arrives));
        }

        /** Returns bytes per second. */
        double run(long lasts) {
            long end = now + lasts, before = taken;
            lines.clear();
            for (; now < end; now += MS) {
                for (Event e; (e = later.peek()) != null && e.at <= now; ) { later.remove(); e.what.run(); }
                for (Upload u : uploads) {
                    u.ready = Math.min(u.ready + u.slow / 1000, 1 << 20);
                    u.send();
                }
                lines.add(Math.max(busy - now, 0));
            }
            Collections.sort(lines);
            return (taken - before) * (double) SECOND / lasts;
        }

        /** The line that is not exceeded for nine tenths of the last run. */
        long line() { return lines.get(lines.size() * 9 / 10) / MS; }
    }

    public static void main(String[] args) {
        // A long way to the laptop must not make an upload slow.
        for (int trip : new int[]{4, 30, 130}) {
            double[] speed = new double[2];
            for (int i = 0; i < 2; i++) {
                Wifi w = new Wifi(i == 0, trip * MS, 100e6, 1);
                w.upload();
                w.run(3 * SECOND);
                speed[i] = w.run(5 * SECOND);
            }
            check(speed[1] > Math.min(8 * speed[0], 80e6), "%d ms: %.1f MB/s with fixed credit, %.1f MB/s with the tuner", trip, speed[0] / 1e6, speed[1] / 1e6);
        }
        // Neither must a Wi-Fi that falters. A line stays short.
        for (double[] c : new double[][]{{5, 3, 30e6, 1}, {5, 40, 30e6, 1}, {130, 20, 10e6, 1}, {8, 0, 3e6, 4}, {8, 0, 3e6, 1}, {5, 3, 20e6, 4}}) {
            double slowest = Double.MAX_VALUE, before = Double.MAX_VALUE;
            long line = 0;
            for (int seed = 0; seed < 6; seed++) for (int i = 0; i < 2; i++) {
                Wifi w = new Wifi(i == 0, (long) c[0] * MS, c[2], seed);
                w.shake = c[1] * MS;
                for (int k = 0; k < c[3]; k++) w.upload();
                w.run(3 * SECOND);
                for (int k = 0; k < 6; k++) {
                    double speed = w.run(5 * SECOND);
                    if (i == 0) before = Math.min(before, speed);
                    else {
                        slowest = Math.min(slowest, speed);
                        line = Math.max(line, w.line());
                    }
                }
            }
            check(slowest > (c[1] > c[0] ? .4 : .75) * c[2] && slowest > .9 * before && line < 60 + c[0] / 2,
                    "%.0f ms +- %.0f ms, %.0f MB/s, %.0f uploads: at least %.1f MB/s, and %.1f with fixed credit, a line of %d ms at most", c[0], c[1], c[2] / 1e6, c[3], slowest / 1e6, before / 1e6, line);
        }
        // The Wi-Fi gets slow, and fast again.
        Wifi w = new Wifi(false, 5 * MS, 60e6, 1);
        w.shake = 3 * MS;
        w.upload();
        w.run(10 * SECOND);
        w.rate = 3e6;
        w.run(2 * SECOND);
        double slow = w.run(5 * SECOND);
        long line = w.line();
        w.rate = 60e6;
        w.run(2 * SECOND);
        double fast = w.run(5 * SECOND);
        check(slow > 2.7e6 && line < 40 && fast > 50e6, "60 to 3 MB/s: %.1f MB/s with a line of %d ms, and %.1f MB/s afterwards", slow / 1e6, line, fast / 1e6);
        // The way gets long, and short again.
        w = new Wifi(false, 5 * MS, 60e6, 1);
        w.shake = 3 * MS;
        w.upload();
        w.run(10 * SECOND);
        w.trip = 130 * MS;
        w.run(2 * SECOND);
        double far = w.run(5 * SECOND);
        w.trip = 5 * MS;
        w.run(2 * SECOND);
        double near = w.run(5 * SECOND);
        check(far > 10e6 && near > 50e6, "5 to 130 ms: %.1f MB/s, and %.1f MB/s afterwards", far / 1e6, near / 1e6);
        // Small uploads must not take the credit of a large one.
        w = new Wifi(false, 30 * MS, 60e6, 1);
        w.upload();
        w.run(3 * SECOND);
        double alone = w.run(5 * SECOND);
        for (int i = 0; i < 20; i++) w.upload().slow = 40e3;
        double with = w.run(5 * SECOND);
        check(with > .9 * alone, "%.1f MB/s alone, %.1f MB/s with 20 small uploads", alone / 1e6, with / 1e6);
        // A new connection of the laptop starts over, and does not wait for a lost answer.
        CreditTuner t = new CreditTuner();
        CreditTuner.Flow f = new CreditTuner.Flow();
        t.join();
        int lost = t.arrive(SECOND, 1000, f);
        t.leave();
        t.join();
        int next = t.arrive(SECOND + MS, 1000, f);
        t.answer(SECOND + 2 * MS, lost);
        check(lost != 0 && next != 0 && next != lost && t.window(SECOND + 2 * MS, f) == CREDIT, "a new question after a lost one");
        System.out.println("PASS CreditTuner");
    }

    private static void check(boolean ok, String what, Object... values) {
        System.out.println("  " + String.format(what, values));
        if (!ok) throw new AssertionError(String.format(what, values));
    }
}
