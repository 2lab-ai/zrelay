package ai.twolab.relay;

import java.util.ArrayDeque;
import java.util.Arrays;
import java.util.PriorityQueue;
import java.util.Random;

/** Uploads on an emulated mobile network, in virtual time. */
public final class UploadPaceTest {
    private static final long MS = 1_000_000, SECOND = 1000 * MS;
    private static final double MBIT = 1e6 / 8;

    /**
     * That network has one queue for everything: an upload fills it as far as its
     * window goes, and whoever comes later waits.
     */
    private static final class Cell {
        final Random random;
        long now = 1000 * SECOND;
        double rate, base = 30 * MS, near;   // near: somebody on the way who opens connections
        double room;                         // bytes that fit in the queue, TCP leaves some of it free
        int window = 512 << 10, memory = 128 << 10; // bytes of one upload in the queue and in the phone
        boolean deaf, own;                   // no answer to questions, an upload of the phone itself
        boolean waits;                       // a new connection waits in the line too
        boolean idle;                        // nothing to upload
        long silentUntil;                    // the radio stops
        boolean unsteady;
        long nextPause = Long.MAX_VALUE;

        final UploadPace pace = new UploadPace(null, () -> now);
        final int[] stored, queued;          // of every upload
        final ArrayDeque<int[]> queue = new ArrayDeque<>(); // {upload or kind, bytes, index of a small message}
        final PriorityQueue<long[]> later = new PriorityQueue<>((a, b) -> Long.compare(a[0], b[0]));
        double waiting, budget;
        long sent, opened, nextRound, nextSmall, turn, questions;
        int next, connections;
        boolean watching;
        long[] trips = new long[1 << 16];
        int small;

        static final int QUESTION = -1, SMALL = -2, OWN = -3, ANSWER = -4, OPENED = -5;

        Cell(double mbit, int uploads, long seed) {
            rate = mbit * MBIT;
            room = rate / 2;
            stored = new int[uploads];
            queued = new int[uploads];
            random = new Random(seed);
        }

        void put(int who, int bytes, long at) {
            queue.add(new int[]{who, bytes, (int) (at >>> 32), (int) at});
            waiting += bytes;
        }

        void run(long lasts) {
            for (long end = now + lasts; now < end; now += MS) step();
        }

        private void step() {
            for (long[] e; (e = later.peek()) != null && e[0] <= now; ) {
                later.remove();
                if (e[1] == ANSWER) pace.answer(e[2], e[0]);
                else if (e[1] == OPENED) { pace.opened(e[2]); connections++; }
                else trips[small++] = e[2];
            }
            // The uploads take turns, as in MuxServer.
            for (int tries = 0; !idle && stored.length > 0 && tries < stored.length; ) {
                if (stored[next] >= memory) { next = (next + 1) % stored.length; tries++; continue; }
                if (turn == 0) turn = pace.reserve(now, UploadPace.TURN);
                if (turn > now) break;
                turn = 0;
                stored[next] += UploadPace.TURN;
                next = (next + 1) % stored.length;
                tries = 0;
                if (pace.count(now, UploadPace.TURN)) { watching = true; nextRound = now; opened = 0; }
            }
            if (watching && now >= nextRound) {
                watching = pace.steer(now);
                nextRound = now + 100 * MS + random.nextInt((int) (50 * MS));
                if (watching && (opened == 0 || now - opened > 45 * SECOND)) {
                    opened = now;
                    long took = (long) (near > 0 ? near : base);
                    if (waits) took += (long) (waiting / rate * SECOND);
                    later.add(new long[]{now + took, OPENED, took});
                } else if (watching && connections > 0) {
                    questions++;
                    pace.ask(now);
                    put(QUESTION, 71, now);
                }
            }
            if (now >= nextSmall) {
                nextSmall = now + 20 * MS;
                put(SMALL, 100, now);
            }
            for (boolean more = true; more && waiting < room * .8; ) {
                more = false;
                for (int i = 0; i < stored.length && waiting < room * .8; i++) {
                    int n = Math.min(1400, stored[i] - queued[i]);
                    if (n <= 0 || queued[i] >= window) continue;
                    queued[i] += n;
                    put(i, n, now);
                    more = true;
                }
                if (own && waiting < room * .8) { put(OWN, 1400, now); more = true; }
            }
            if (unsteady) {
                if (nextPause == Long.MAX_VALUE) nextPause = now + (long) (-Math.log(1 - random.nextDouble()) * 800 * MS);
                if (now >= nextPause) { silentUntil = now + (50 + random.nextInt(300)) * MS; nextPause = Long.MAX_VALUE; }
            }
            if (now < silentUntil) return;
            budget = Math.min(budget + rate / 1000, 64 << 10);
            for (int[] d; (d = queue.peek()) != null && budget >= d[1]; ) {
                queue.remove();
                budget -= d[1];
                waiting -= d[1];
                long at = (long) d[2] << 32 | d[3] & 0xffffffffL;
                if (d[0] >= 0) { stored[d[0]] -= d[1]; queued[d[0]] -= d[1]; sent += d[1]; }
                else if (d[0] == QUESTION && !deaf) later.add(new long[]{now + (long) base, ANSWER, at});
                else if (d[0] == SMALL) later.add(new long[]{now + (long) base, SMALL, now + (long) base - at});
            }
            if (queue.isEmpty()) budget = 0;
        }

        /** Checks what the small messages and the uploads get. Times are in milliseconds. */
        void check(String what, long lasts, int half, int tenth, double least) {
            small = 0;
            sent = 0;
            run(lasts);
            double share = sent / rate / lasts * SECOND;
            long[] all = Arrays.copyOf(trips, small);
            Arrays.sort(all);
            long middle = all[small / 2] / MS, most = all[small * 9 / 10] / MS;
note(what, middle, most, (int) (100 * share), half, tenth, (int) (100 * least));
        }
    }

    // The worst value of each case.
    private static final java.util.LinkedHashMap<String, long[]> worst = new java.util.LinkedHashMap<>();

    private static void note(String what, long middle, long most, int share, int half, int tenth, int least) {
        long[] w = worst.computeIfAbsent(what, k -> new long[]{0, 0, 1000, half, tenth, least});
        w[0] = Math.max(w[0], middle);
        w[1] = Math.max(w[1], most);
        w[2] = Math.min(w[2], share);
    }

    private static void report() {
        boolean bad = false;
        for (java.util.Map.Entry<String, long[]> e : worst.entrySet()) {
            long[] w = e.getValue();
            boolean fails = w[0] > w[3] || w[1] > w[4] || w[2] < w[5];
            bad |= fails;
            System.out.printf("  %-44s %4d ms, 90%% within %4d ms, uploads use %3d%%%s%n", e.getKey(), w[0], w[1], w[2], fails ? "  FAILS" : "");
        }
        if (bad) throw new AssertionError("Too slow");
    }
    private interface Case { void run(long seed); }

    // The worst of several runs counts. Chance decides when a question is asked.
    private static void each(Case c) { for (long seed = 1; seed <= 12; seed++) c.run(seed); }

    public static void main(String[] args) {
        for (int mbit : new int[]{4, 20, 60}) for (int uploads : new int[]{1, 4, 8}) each(seed -> {
            Cell c = new Cell(mbit, uploads, seed);
            c.run(10 * SECOND);
            c.check(mbit + " Mbit/s, " + uploads + " uploads", 20 * SECOND, 90, 160, .85);
        });
        // The line is long before anybody watches it.
        for (double mbit : new double[]{1.5, 20}) for (int uploads : new int[]{1, 12}) each(seed -> {
            Cell c = new Cell(mbit, uploads, seed);
            c.room = 1 << 20;
            c.memory = 256 << 10;
            for (int i = 0; i < uploads; i++) c.stored[i] = 256 << 10;
            c.run(60 * SECOND);
            c.check(mbit + " Mbit/s, " + uploads + " uploads from before", 30 * SECOND, 200, 300, .8);
        });
        each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.run(10 * SECOND);
            for (int mbit : new int[]{6, 40, 4, 20}) {
                c.rate = mbit * MBIT;
                c.room = c.rate / 2;
                c.run(15 * SECOND);
                c.check("the network changes to " + mbit + " Mbit/s", 15 * SECOND, 100, 350, .7);
            }
        });
        each(seed -> {
            Cell c = new Cell(20, 3, seed);
            c.unsteady = true;
            c.run(10 * SECOND);
            c.check("a radio that stops now and then", 240 * SECOND, 120, 450, .5);
        });
        for (int uploads : new int[]{1, 8}) each(seed -> {
            Cell c = new Cell(20, uploads, seed);
            c.run(20 * SECOND);
            c.base = 250 * MS;
            c.run(50 * SECOND);
            c.check("far away for another reason, " + uploads + " uploads", 20 * SECOND, 320, 400, .8);
        });
        // A longer way looks like a line at first. It takes the pace up to 45 seconds to find out.
        for (int far : new int[]{100, 300}) each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.run(20 * SECOND);
            c.base = far * MS;
            c.run(45 * SECOND);
            c.check("45 seconds after the way got longer, " + far + " ms", 15 * SECOND, far + 90, far + 250, .7);
        });
        // An upload that ended slowly must not make the next one slow.
        for (int pause : new int[]{8, 30, 90}) each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.run(20 * SECOND);
            c.base = 120 * MS;
            c.run(20 * SECOND);
            c.idle = true;
            c.run(pause * SECOND);
            c.idle = false;
            c.base = 30 * MS;
            c.run(4 * SECOND);
            c.check("4 seconds after a pause of " + pause + " seconds", 8 * SECOND, 150, 350, .8);
        });
        // On some phones a new connection has to wait in the line like everything else.
        for (int uploads : new int[]{1, 8}) each(seed -> {
            Cell c = new Cell(20, uploads, seed);
            c.waits = true;
            c.run(20 * SECOND);
            c.rate = 6 * MBIT;
            c.room = c.rate / 2;
            c.run(30 * SECOND);
            c.check("6 Mbit/s, connections wait too, " + uploads + " uploads", 15 * SECOND, 150, 300, .7);
        });
        for (int base : new int[]{20, 50, 80, 150}) each(seed -> {
            Cell c = new Cell(20, 3, seed);
            c.base = base * MS;
            c.near = 5 * MS;
            c.run(45 * SECOND);
            c.check("somebody near opens connections, " + base + " ms", 720 * SECOND, base + 120, base + 250, .8);
        });
        each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.near = 500 * MS;
            c.run(15 * SECOND);
            c.check("connections open slowly", 120 * SECOND, 90, 160, .85);
        });
        for (int base : new int[]{30, 250}) for (int stop : new int[]{700, 1500, 3500, 8000}) each(seed -> {
            Cell c = new Cell(20, 3, seed);
            c.base = base * MS;
            c.run(20 * SECOND);
            for (int i = 0; i < 2; i++) { c.silentUntil = c.now + stop * MS; c.run((stop + 1000) * MS); }
            c.check("after breaks of " + stop + " ms, " + base + " ms", 20 * SECOND, base + 90, base + 300, base > 100 ? .55 : .7);
        });
        each(seed -> {
            Cell c = new Cell(20, 1, seed);
            c.deaf = true;
            c.run(15 * SECOND);
            long before = c.questions;
            c.check("no answers", 240 * SECOND, 1000, 1000, .9);
            if (before == 0 || c.questions - before > 4 * before) throw new AssertionError(c.questions + " questions");
            Cell d = new Cell(20, 1, seed);
            d.run(10 * SECOND);
            d.deaf = true;
            d.run(30 * SECOND);
            d.check("the server goes away", 60 * SECOND, 1000, 1000, .85);
        });
        for (double mbit : new double[]{1.5, 3}) for (int uploads : new int[]{1, 12, 40}) each(seed -> {
            Cell c = new Cell(mbit, uploads, seed);
            c.run(40 * SECOND);
            c.check(mbit + " Mbit/s, " + uploads + " uploads", 60 * SECOND, 200, 350, .8);
        });
        each(seed -> {
            Cell c = new Cell(40, 4, seed);
            c.base = 900 * MS;
            c.run(30 * SECOND);
            c.check("a satellite", 20 * SECOND, 1000, 1300, .7);
            Cell d = new Cell(20, 3, seed);
            d.run(20 * SECOND);
            d.own = true;
            d.check("next to an upload of the phone", 600 * SECOND, 1000, 1000, .25);
        });
        UploadPace p = new UploadPace(null, () -> 0);
        for (long t = SECOND; t < 60 * SECOND; t += 100 * MS) if (p.count(t, 5000)) throw new AssertionError("Watched without need");
        if (p.reserve(60 * SECOND, 1 << 20) != 60 * SECOND || p.limit() != 0) throw new AssertionError("Limited without need");
        report();
        System.out.println("Upload pace PASS: small messages stay fast next to uploads on slow, fast, changing and unsteady networks");
    }
}
