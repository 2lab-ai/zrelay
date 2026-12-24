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
    private static final class Cell implements UploadPace.Receipts {
        final Random random;
        long now = 1000 * SECOND;
        double rate, base = 30 * MS, near;   // near: somebody on the way who opens connections
        double room;                         // bytes that fit in the queue, TCP leaves some of it free
        int window = 512 << 10, memory = 128 << 10; // bytes of one upload in the queue, and behind it in the phone
        boolean deaf, own;                   // no answer to questions, an upload of the phone itself
        boolean waits;                       // a new connection waits in the line too
        double appRate, app;                 // of what there is to upload, bytes per second, zero without a limit
        double slowRate, slow;               // of the first upload, if its server is slow
        boolean idle;                        // nothing to upload
        long silentUntil;                    // the radio stops
        boolean unsteady;
        long nextPause = Long.MAX_VALUE;

        final UploadPace pace = new UploadPace(null, this, () -> now);
        final UploadPace.Upload[] uploads;
        final java.util.Map<java.net.Socket, Integer> sockets = new java.util.IdentityHashMap<>();
        final long[] confirmed;              // what the servers have, as the phone knows it
        int receipts;                        // open ones
        boolean blind;                       // no receipts
        int flows;                           // so many of the uploads go over UDP
        final int[] stored, queued;          // of every upload
        final ArrayDeque<int[]> queue = new ArrayDeque<>(); // {upload or kind, bytes, index of a small message}
        final PriorityQueue<long[]> later = new PriorityQueue<>((a, b) -> Long.compare(a[0], b[0]));
        double waiting, budget;
        long sent, opened, nextRound, nextSmall, turn, questions;
        int next, connections;
        boolean watching;
        long[] trips = new long[1 << 16];
        int small;

        static final int QUESTION = -1, SMALL = -2, OWN = -3, ANSWER = -4, OPENED = -5, CONFIRMED = -10;

        Cell(double mbit, int uploads, long seed) {
            rate = mbit * MBIT;
            room = rate / 2;
            stored = new int[uploads];
            queued = new int[uploads];
            confirmed = new long[uploads];
            this.uploads = new UploadPace.Upload[uploads];
            for (int i = 0; i < uploads; i++) {
                java.net.Socket s = new java.net.Socket();
                sockets.put(s, i);
                this.uploads[i] = new UploadPace.Upload(s);
            }
            random = new Random(seed);
        }

        @Override public UploadPace.Receipt of(java.net.Socket upload) {
            if (blind) return null;
            int i = sockets.get(upload);
            receipts++;
            return new UploadPace.Receipt() {
                public long bytes() { return confirmed[i]; }
                public boolean all() { return stored[i] == 0; }
                public boolean waits() { return stored[i] > queued[i]; }
                public void close() { receipts--; }
            };
        }

        void put(int who, int bytes, long at) {
            queue.add(new int[]{who, bytes, (int) (at >>> 32), (int) at});
            waiting += bytes;
        }

        /** The time until everything that the phone can store has left at the lower speed, and half of that. */
        long drain() {
            double stored = room + (this.stored.length - flows) * memory;
            return (long) (1.5 * stored / (rate - Math.min(rate / 2, 80 << 10)) * SECOND);
        }

        void run(long lasts) {
            for (long end = now + lasts; now < end; now += MS) step();
        }

        private void step() {
            for (long[] e; (e = later.peek()) != null && e[0] <= now; ) {
                later.remove();
                if (e[1] == ANSWER) pace.answer(e[2], e[0]);
                else if (e[1] <= CONFIRMED) confirmed[(int) (CONFIRMED - e[1])] += e[2];
                else if (e[1] == OPENED) { pace.opened(e[2]); connections++; }
                else trips[small++] = e[2];
            }
            // The uploads take turns, as in MuxServer.
            app = Math.min(app + appRate / 1000, 64 << 10);
            // Without a limit datagrams never wait, but the Wi-Fi brings only so many.
            for (int tries = 0, turns = 0; !idle && stored.length > 0 && tries < stored.length && turns < 64; turns++) {
                if (appRate > 0 && app < UploadPace.TURN) break;
                boolean udp = next < flows;
                if (!udp && stored[next] - queued[next] >= memory) { next = (next + 1) % stored.length; tries++; continue; }
                if (turn == 0) turn = pace.reserve(now, UploadPace.TURN);
                if (turn > now) break;
                turn = 0;
                // Nobody stores datagrams. What does not fit is lost.
                if (!udp) stored[next] += UploadPace.TURN;
                else for (int i = 0; i < UploadPace.TURN / 1400 && waiting < room; i++) { stored[next] += 1400; queued[next] += 1400; put(next, 1400, now); }
                int from = next;
                next = (next + 1) % stored.length;
                tries = 0;
                app -= appRate > 0 ? UploadPace.TURN : 0;
                if (pace.count(now, UploadPace.TURN, udp ? UploadPace.DATAGRAMS : uploads[from])) { watching = true; nextRound = now; opened = 0; }
            }
            if (watching && now >= nextRound) {
                watching = pace.steer(now);
                nextRound = now + 100 * MS + random.nextInt((int) (50 * MS));
                if (watching && (opened == 0 || now - opened > 45 * SECOND && pace.renews())) {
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
            slow = Math.min(slow + slowRate / 1000, 64 << 10);
            for (boolean more = true; more && waiting < room * .8; ) {
                more = false;
                for (int i = 0; i < stored.length && waiting < room * .8; i++) {
                    int n = Math.min(1400, stored[i] - queued[i]);
                    if (n <= 0 || queued[i] >= window || i == 0 && slowRate > 0 && slow < n) continue;
                    if (i == 0) slow -= n;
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
                if (d[0] >= 0) { stored[d[0]] -= d[1]; queued[d[0]] -= d[1]; sent += d[1]; later.add(new long[]{now + (long) base, CONFIRMED - d[0], d[1]}); }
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
            System.out.printf("  %-64s %4d ms, 90%% within %4d ms, uploads use %3d%%%s%n", e.getKey(), w[0], w[1], w[2], fails ? "  FAILS" : "");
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
            for (int i = 0; i < uploads; i++) { c.stored[i] = 256 << 10; c.pace.count(c.now, 1, c.uploads[i]); }
            c.run(60 * SECOND);
            c.check(mbit + " Mbit/s, " + uploads + " uploads from before", 30 * SECOND, 200, 300, .8);
        });
        for (int uploads : new int[]{1, 4}) each(seed -> {
            Cell c = new Cell(uploads == 1 ? 1 : 1.5, uploads, seed);
            c.room = 1 << 20;
            c.memory = 256 << 10 >> uploads / 4;
            for (int i = 0; i < uploads; i++) { c.stored[i] = c.memory; c.pace.count(c.now, 1, c.uploads[i]); }
            c.run(60 * SECOND);
            c.check((uploads == 1 ? "1" : "1.5") + " Mbit/s, " + uploads + " smaller uploads from before", 30 * SECOND, 200, 300, .8);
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
            c.check("a radio that stops now and then", 240 * SECOND, 120, 600, .5);
        });
        for (int uploads : new int[]{1, 8}) each(seed -> {
            Cell c = new Cell(20, uploads, seed);
            c.run(20 * SECOND);
            c.base = 250 * MS;
            c.run(50 * SECOND);
            c.check("far away for another reason, " + uploads + " uploads", 20 * SECOND, 320, 400, .8);
        });
        // A longer way looks like a line at first. What arrives tells the difference.
        for (int far : new int[]{100, 300}) for (boolean udp : new boolean[]{false, true}) each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.flows = udp ? 4 : 0;
            c.run(20 * SECOND);
            c.base = far * MS;
            int wait = udp ? 10 : 6;
            c.run(wait * SECOND);
            c.check(wait + " seconds after the way got longer, " + far + " ms" + (udp ? ", UDP" : ""), 10 * SECOND, far + 110, far + 300, .7);
        });
        for (int far : new int[]{500, 1000}) each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.window = 4 << 20; // enough for that way
            c.run(20 * SECOND);
            c.base = far * MS;
            c.run(10 * SECOND);
            c.check("10 seconds after the way got longer, " + far + " ms", 10 * SECOND, far + 200, far + 500, .8);
        });
        for (int far : new int[]{100, 300}) {
            // The uploads pause while it is not certain yet.
            for (int pause : new int[]{1200, 2000, 3500}) each(seed -> {
                Cell c = new Cell(20, 4, seed);
                c.run(20 * SECOND);
                c.base = far * MS;
                c.run(3 * SECOND + seed * 200 * MS);
                c.idle = true;
                c.run(pause * MS);
                c.idle = false;
                c.check("a longer way, then a pause of " + pause + " ms, " + far + " ms", 10 * SECOND, far + 200, far + 500, .8);
            });
            each(seed -> {
                Cell c = new Cell(20, 4, seed);
                c.run(20 * SECOND);
                c.appRate = 500e3;
                c.run(5 * SECOND);
                c.base = far * MS;
                c.run(10 * SECOND);
                c.appRate = 0;
                c.run(2 * SECOND);
                c.check("a longer way with little to upload, " + far + " ms", 10 * SECOND, far + 200, far + 500, .8);
            });
            each(seed -> {
                Cell c = new Cell(20, 4, seed);
                c.flows = 2;
                c.run(20 * SECOND);
                c.base = far * MS;
                c.run(10 * SECOND);
                c.check("10 seconds after the way got longer, " + far + " ms, TCP and UDP", 10 * SECOND, far + 200, far + 500, .7);
            });
            each(seed -> {
                Cell c = new Cell(20, 4, seed);
                c.slowRate = 50e3;
                c.run(20 * SECOND);
                c.base = far * MS;
                c.run(10 * SECOND);
                c.check("10 seconds after the way got longer, " + far + " ms, one server is slow", 10 * SECOND, far + 200, far + 500, .8);
            });
        }
        // The network gets slower by any amount. That must never look like a longer way.
        // Its queue holds as many bytes as before, which may be many seconds, or gets smaller too.
        String[] kinds = {"TCP", "UDP", "TCP and UDP", "connections wait too"};
        for (int kind = 0; kind < 4; kind++) {
            int k = kind;
            for (int from : new int[]{10, 20, 50}) for (double to : new double[]{1, 1.5, 3, 4, 6, 8, 12, 25}) for (int uploads : new int[]{1, 2, 4, 8}) for (int room : new int[]{0, 1220 << 10}) each(seed -> {
                if (to >= from || k == 2 && uploads == 1 || seed > 3) return;
                Cell c = new Cell(from, uploads, seed);
                c.flows = k == 1 ? uploads : k == 2 ? uploads / 2 : 0;
                c.waits = k == 3;
                if (room > 0) c.room = room;
                c.run(20 * SECOND);
                c.rate = to * MBIT;
                if (room == 0) c.room = c.rate / 2;
                c.run(25 * SECOND + c.drain());
                c.check("a slower network, " + kinds[k], 10 * SECOND, 200, 400, .7);
            });
            for (double mbit : new double[]{1, 1.5, 2, 3, 8}) for (int uploads : new int[]{1, 4, 12}) for (int room : new int[]{256, 1024, 2048}) each(seed -> {
                if (k == 2 && uploads == 1 || seed > 3) return;
                Cell c = new Cell(mbit, uploads, seed);
                c.flows = k == 1 ? uploads : k == 2 ? uploads / 2 : 0;
                c.waits = k == 3;
                c.room = room << 10;
                c.run(25 * SECOND + c.drain());
                c.check("a slow network with a long queue, " + kinds[k], 20 * SECOND, 200, 400, .7);
            });
        }
        // The first line of a new upload tells how fast the network is, so no time is lost afterwards.
        for (int flows : new int[]{0, 1, 2, 4}) for (int mbit : new int[]{4, 8}) each(seed -> {
            Cell c = new Cell(mbit, 4, seed);
            c.flows = flows;
            c.room = 1300 << 10;
            c.run(6 * SECOND);
            c.check("6 seconds after the start, " + mbit + " Mbit/s, " + flows + " of 4 uploads over UDP", 8 * SECOND, 120, 600, .8);
        });
        // Without receipts nobody sees what the phone has stored, but it may still be leaving.
        for (int uploads : new int[]{4, 12, 40}) for (int room : new int[]{1024, 2048}) each(seed -> {
            if (seed > 3) return;
            Cell c = new Cell(1, uploads, seed);
            c.blind = true;
            c.room = room << 10;
            c.run(240 * SECOND);
            c.check("a slow network with a long queue, no receipts", 30 * SECOND, 200, 400, .7);
        });
        // The way gets longer and the network slower at the same time.
        for (int flows : new int[]{0, 1, 2, 4}) for (double part : new double[]{.6, .2, .1}) for (int far : new int[]{100, 300}) each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.flows = flows;
            c.room = 512 << 10;
            c.run(20 * SECOND);
            c.base = far * MS;
            c.rate *= part;
            c.run(45 * SECOND);
            c.check("farther and slower, " + far + " ms, " + flows + " of 4 uploads over UDP", 10 * SECOND, far + 200, far + 500, .7);
        });
        // Nobody can tell on a phone without receipts, so it takes up to 45 seconds there.
        for (int uploads : new int[]{1, 8}) each(seed -> {
            Cell c = new Cell(20, uploads, seed);
            c.blind = true;
            c.run(10 * SECOND);
            c.check("no receipts, " + uploads + " uploads", 20 * SECOND, 90, 160, .85);
            c.rate = 4 * MBIT;
            c.room = c.rate / 2;
            c.run(25 * SECOND);
            c.check("no receipts, 4 Mbit/s, " + uploads + " uploads", 15 * SECOND, 150, 350, .7);
            c.base = 120 * MS;
            c.run(45 * SECOND);
            c.check("no receipts, 45 seconds after the way got longer, " + uploads + " uploads", 15 * SECOND, 250, 400, .7);
        });
        // Datagrams do not wait for the network, and the ones that find it full are lost.
        for (int mbit : new int[]{4, 20, 60}) for (int uploads : new int[]{1, 6}) each(seed -> {
            Cell c = new Cell(mbit, uploads, seed);
            c.flows = uploads;
            c.run(15 * SECOND);
            c.check(mbit + " Mbit/s, " + uploads + " uploads over UDP", 20 * SECOND, 100, 180, .75);
        });
        each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.flows = 4;
            c.run(10 * SECOND);
            for (int mbit : new int[]{6, 40, 4, 20}) {
                c.rate = mbit * MBIT;
                c.room = c.rate / 2;
                c.run(15 * SECOND);
                c.check("the network changes to " + mbit + " Mbit/s, UDP", 15 * SECOND, 100, 350, .65);
            }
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
        // A very long line that is not from these uploads does not hold them back forever, nor does a very long way.
        for (int flows : new int[]{0, 1, 3}) for (int mbit : new int[]{2, 4}) each(seed -> {
            if (seed > 4) return;
            Cell c = new Cell(mbit, 3, seed);
            c.flows = flows;
            c.room = mbit << 19;
            c.run(20 * SECOND);
            c.own = true;
            c.run(100 * SECOND);
            c.check("next to a long line of the phone, " + flows + " of 3 uploads over UDP", 180 * SECOND, 3800, 4500, .6);
        });
        for (int flows : new int[]{0, 2, 4}) for (int from : new int[]{30, 900}) for (int far : new int[]{2100, 2500, 3200}) each(seed -> {
            if (seed > 4) return;
            Cell c = new Cell(20, 4, seed);
            c.flows = flows;
            c.window = 8 << 20;
            c.room = 1 << 20;
            c.base = from * MS;
            c.run(40 * SECOND);
            c.base = far * MS;
            c.run(120 * SECOND);
            c.check("a very long way, " + far + " ms, " + flows + " of 4 uploads over UDP", 40 * SECOND, far + 200, far + 600, .65);
        });
        // A step down makes the line shorter. That does not show that the step was needless.
        for (boolean far : new boolean[]{false, true}) each(seed -> {
            Cell c = new Cell(20, 4, seed);
            c.blind = true;
            c.window = 8 << 20;
            c.base = far ? SECOND : 150 * MS;
            c.room = far ? 4 << 20 : c.rate * .15;
            c.run(60 * SECOND);
            c.rate *= far ? .3 : .6;
            if (!far) c.room = c.rate * .15;
            c.check("right after the network got slower, " + (far ? "1000" : "150") + " ms, no receipts", (far ? 30 : 15) * SECOND, far ? 1480 : 235, far ? 9000 : 400, .6);
        });
        // A thread may still count what it sent while another one ends the connection.
        Cell ended = new Cell(20, 2, 1);
        ended.run(5 * SECOND);
        if (ended.receipts != 2) throw new AssertionError(ended.receipts + " receipts for 2 uploads");
        for (UploadPace.Upload u : ended.uploads) {
            ended.pace.forget(u);
            ended.pace.count(ended.now, 1000, u);
        }
        UploadPace.Upload unused = new UploadPace.Upload(ended.sockets.keySet().iterator().next());
        ended.pace.forget(unused);
        ended.pace.count(ended.now, 1000, unused);
        if (ended.receipts != 0) throw new AssertionError(ended.receipts + " receipts for ended uploads");
        // A watch that ends without answers may still clean up while the next one runs.
        long[] clock = {1000 * SECOND};
        UploadPace two = new UploadPace(null, null, () -> clock[0]);
        two.count(clock[0], 1 << 20, null);
        two.opened(30 * MS);
        two.ask(clock[0]);
        two.answer(clock[0], clock[0] += 30 * MS);
        int first = two.current();
        while (two.steer(clock[0])) { clock[0] += 100 * MS; two.count(clock[0], 1 << 16, null); }
        clock[0] += 100 * MS;
        if (!two.count(clock[0], 1 << 20, null) || two.limit() == 0) throw new AssertionError("No second watch");
        two.ended(clock[0], first);
        if (two.limit() == 0 || two.count(clock[0], 1 << 20, null)) throw new AssertionError("The first watch ended the second one");
        two.ended(clock[0], two.current());
        if (two.limit() != 0) throw new AssertionError("A limit without a watch");
        UploadPace p = new UploadPace(null, null, () -> 0);
        for (long t = SECOND; t < 60 * SECOND; t += 100 * MS) if (p.count(t, 5000, null)) throw new AssertionError("Watched without need");
        if (p.reserve(60 * SECOND, 1 << 20) != 60 * SECOND || p.limit() != 0) throw new AssertionError("Limited without need");
        report();
        System.out.println("Upload pace PASS: small messages stay fast next to uploads on slow, fast, changing and unsteady networks");
    }
}
