package ai.twolab.relay;

import static ai.twolab.relay.MuxProtocol.CREDIT;
import static ai.twolab.relay.MuxProtocol.TCP_SIZE;

import java.util.Arrays;

/**
 * Finds how much a stream of a laptop may have on the way before the phone
 * confirms it: its speed x (2 x the round trip to the laptop + LINE). So it can
 * double its speed with every round trip until something else limits it, and a
 * Wi-Fi that falters does not. It also bounds the line in the Wi-Fi that everything
 * else has to wait in.
 *
 * The round trip is the one without such a line. If an answer takes longer than the
 * formula allows, a trial takes most of the credit away for a few answers. If they
 * come sooner then and the data as fast as before, it was a line. If they do not
 * come sooner, the way itself got longer.
 *
 * One tuner serves all carriers of a laptop. Connect does the same for downloads.
 * All times are in nanoseconds.
 */
final class CreditTuner {
    private static final long MS = 1_000_000, SECOND = 1000 * MS;
    private static final long LINE = 20 * MS;
    private static final long STEP = 40 * MS;       // the shortest measurement of a speed
    private static final long LONG = 200 * MS;      // enough for a slow stream
    private static final long KEEP = 2 * SECOND;    // the best speed counts for one to two of these
    private static final long REST = 10 * SECOND;   // a stream without data starts from CREDIT again
    private static final long LOST = 3 * SECOND;    // without an answer from the laptop
    private static final long AGAIN = SECOND;       // between two trials
    private static final long SURE = 10 * SECOND;   // the round trip needs a new proof
    private static final long LINED = 30 * SECOND;  // after a line, streams start with little credit
    private static final int SHORT = 4096;          // of a stream in a trial
    static final int MOST = 2 * 1024 * 1024;        // of one stream
    static final int SPARE = 8 * 1024 * 1024;       // of all streams of a carrier beyond CREDIT for each

    /** The speed of one stream, in bytes per second. */
    static final class Flow {
        private long since, until;                  // until: of best
        private int bytes, step, lines;
        private boolean started;
        private double best, older, last, trial;    // trial: the last one before this step of the trial
    }

    private int carriers;
    private long arrived;                           // of all streams
    private long way, sure;                         // the last proof of way
    private boolean tried;                          // there was a trial

    private int ask;
    private boolean asking;                         // a question is on its way
    private long asked;
    private final long[] trips = new long[5];
    private int have;

    private int trial, steps;                       // the number of its step or zero, and of all trials
    private long since, next;                       // no trial before next
    private boolean waits;
    private long trip;                              // before this step
    private double speed;
    private long part;                              // each stream may send that long
    private long from, begun;                       // this step has less credit since then, and arrived at that time
    private int count;                              // of answers since then, or -1
    private long least;
    private boolean line;                           // proven in this trial
    private boolean narrow;                         // and lately
    private long lined;
    private int lines;                              // voids all speeds from before

    /** Counts data of a stream. It returns a question for the laptop, or zero. */
    synchronized int arrive(long now, int n, Flow f) {
        arrived += n;
        long recent = trips[(have + trips.length - 1) % trips.length], d = now - f.since;
        if (!f.started || d > REST) {
            f.started = true;
            f.since = now;
            f.until = now + KEEP;
            f.bytes = 0;
            f.best = f.older = f.last = f.trial = 0;
            f.lines = lines;
            f.step = steps;
        } else {
            f.bytes += n;
            if (d >= Math.max(recent, STEP) && (f.bytes >= CREDIT || d >= LONG)) {
                f.last = f.bytes * (double) SECOND / d;
                if (now - f.until > 0) {
                    f.older = f.best;
                    f.best = 0;
                    f.until = now + Math.max(KEEP, 8 * recent);
                }
                f.best = Math.max(f.best, f.last);
                f.since = now;
                f.bytes = 0;
            }
        }
        check(f);
        long late = now - asked;
        if (!asking || late > LOST) {
            asking = true;
            asked = now;
            ask = ask % 1_000_000_000 + 1;
            return ask;
        }
        if (late > 2 * (2 * way + LINE) && idle(now)) start(now, late);
        return 0;
    }

    /** Counts the carriers. A question gets lost with its carrier. */
    synchronized void join() { carriers++; }

    /** After the last one, the way to the laptop may be another one. */
    synchronized void leave() {
        asking = false;
        if (--carriers > 0) return;
        carriers = have = trial = 0;
        way = 0;
        tried = waits = narrow = false;
    }

    /** Takes the time of a question. */
    synchronized void answer(long now, int id) {
        if (id != ask || !asking) return;
        long took = Math.max(now - asked, 1000);
        asking = false;
        trips[have++ % trips.length] = took;
        if (trial > 0) { check(now, took); return; }
        long usual = usual(trips.length);
        if (way == 0) {
            // There may be a line already.
            way = usual;
            sure = now + AGAIN - SURE;
        }
        way = Math.min(way, usual);
        if (tried && usual <= way + way / 4 + MS) sure = now;
        long lately = usual(3);
        if (idle(now) && (lately > 2 * way + LINE || now - sure > SURE)) start(now, lately);
    }

    /** The credit of a stream. */
    synchronized int window(long now, Flow f) {
        check(f);
        if (trial > 0) return (int) Math.min(Math.max(f.trial * part / SECOND, f.trial == 0 ? TCP_SIZE : SHORT), MOST);
        if (narrow && now - lined > LINED) narrow = false;
        long time = narrow ? way + way / 4 + LINE / 2 : 2 * way + LINE;
        return (int) Math.min(Math.max(Math.max(f.best, f.older) * time / SECOND, narrow ? TCP_SIZE : CREDIT), MOST);
    }

    private void check(Flow f) {
        if (f.lines != lines) {
            f.lines = lines;
            f.best = f.step >= steps - 1 ? f.trial : 0; // It rested otherwise.
            f.older = 0;
        }
        if (trial > 0 && f.step != steps) {
            f.step = steps;
            f.trial = f.last;
        }
    }

    /** The median of the last n trips. */
    private long usual(int n) {
        n = Math.min(n, have);
        long[] all = new long[n];
        for (int i = 0; i < n; i++) all[i] = trips[(have - 1 - i) % trips.length];
        Arrays.sort(all);
        return all[n / 2];
    }

    private boolean idle(long now) { return trial == 0 && have >= 3 && (!waits || now - next >= 0); }

    private void start(long now, long took) {
        since = now;
        line = false;
        trial = 0;
        trip = took;
        speed = 0;
        step(now);
    }

    private void step(long now) {
        trial++;
        steps++;
        part = Math.min(way + LINE / 2, trip / 2);
        from = now;
        begun = arrived;
        count = -1;
    }

    /** Takes a trip with less credit. */
    private void check(long now, long took) {
        double speed = (arrived - begun) * (double) SECOND / Math.max(now - from, 1000);
        if (++count == 0) {
            // The data from before has arrived by now.
            if (trial == 1) {
                trip = Math.max(trip, took);
                this.speed = speed;
            }
            from = now;
            begun = arrived;
            return;
        }
        least = count == 1 ? took : Math.min(least, took);
        if (count < 3) return;
        if (least < trip * 3 / 4 && speed > .7 * this.speed && trial < 10) {
            line = true;
            trip = least;
            step(now);
            return;
        }
        way = least;
        sure = now;
        tried = waits = true;
        trial = have = 0;
        next = now + Math.max(AGAIN, 5 * (now - since));
        if (line) {
            lines++;
            narrow = true;
            lined = now;
        }
    }
}
