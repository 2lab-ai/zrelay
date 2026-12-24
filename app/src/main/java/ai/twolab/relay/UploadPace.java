package ai.twolab.relay;

import java.io.Closeable;
import java.io.IOException;
import java.net.Socket;
import java.nio.ByteBuffer;
import java.nio.channels.SelectionKey;
import java.nio.channels.Selector;
import java.nio.channels.SocketChannel;
import java.util.HashMap;
import java.util.Iterator;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ThreadLocalRandom;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.LongSupplier;

/**
 * Keeps the uploads of all devices together just below the speed of the mobile
 * network. Whatever that network does not take at once waits in the phone in one
 * line for all apps, and everything small waits behind it.
 *
 * While an upload runs, small DNS questions tell how long that line is. All times
 * are in nanoseconds.
 */
final class UploadPace implements Closeable {
    /** Starts to connect to the DNS server over the network that the uploads use. */
    interface Line { SocketChannel open() throws IOException; }

    /** What the other end of a TCP connection confirmed. */
    interface Receipt extends Closeable {
        /** All bytes so far, less than zero if that is unknown. */
        long bytes();
        /** Whether everything was confirmed when bytes was called last. */
        boolean all();
        /** Whether something had not even left the phone then. */
        boolean waits();
        @Override void close();
    }

    /** Looks at a connection from the side, or returns null. The connection ends only after both are closed. */
    interface Receipts { Receipt of(Socket upload); }

    /** A TCP upload that waits for its turns. End it with forget. */
    static final class Upload {
        private final Socket socket;
        private Receipt receipt;
        private long confirmed, used;
        private boolean ended, unknown; // unknown: the kernel does not say what arrived
        Upload(Socket socket) { this.socket = socket; }
    }

    /** All uploads over UDP. The phone stores nothing of them, and nobody confirms them. */
    static final Upload DATAGRAMS = new Upload(null);

    private static final long MS = 1_000_000, SECOND = 1000 * MS, MINUTE = 60 * SECOND;
    static final int TURN = 16 * 1024;                 // what a stream sends at a time
    private static final long TICK = 100 * MS;         // between two questions at least
    private static final int SLOTS = 10;               // one second
    private static final int ASKED = 256;              // more than 25 seconds, because a line can be that long
    private static final long PERIOD = 10 * SECOND;
    private static final int BUSY = 64 * 1024;         // bytes in one second. Less than this forms no line.
    private static final double FIRST = 1024 * 1024;   // bytes per second
    private static final double LEAST = 80 * 1024;     // more than BUSY, so that an upload at this speed is watched
    private static final long LONG = 60 * MS;          // a line of this length is too long
    private static final long SHORT = 30 * MS;         // up to this length there is room for more
    private static final long SLACK = 5 * MS;          // a timer may be this late
    private static final long DEBT = SECOND;           // sent ahead of the line
    private static final long SETTLE = 1500 * MS;
    private static final long TELL = 1500 * MS;        // enough to measure what arrives
    private static final long HOLD = 800 * MS;         // enough to see who holds the uploads up
    private static final long GIVE_UP = 30 * SECOND;   // if nobody confirms the uploads
    private static final long FAR = 2 * SECOND;        // hardly a network without a line takes longer
    private static final long UNKNOWN = Long.MIN_VALUE;
    private static final long PATIENCE = 5 * SECOND;   // if almost nothing leaves
    private static final double MOSTLY = .8;           // so much of what left has to be known
    private static final int LOOKS = 512;              // more than 50 seconds
    private static final int STORED = 128 * 1024;      // of one upload in the kernel, see RelayService
    private static final int FOLLOWED = 256;           // uploads with a receipt at a time
    private static final long NEARBY = 5 * MINUTE, NEARBY_MOST = 60 * MINUTE;
    private static final long RENEW = 45 * SECOND;     // less than the periods of low together
    private static final long FRESH = SECOND;          // a late answer says that there is a line now
    private static final long BREAK = 400 * MS;        // no answer for this long: the radio stopped
    private static final long QUIET = 3 * SECOND;      // without a connection for the questions
    private static final long DEAD = 10 * SECOND;      // without an answer
    private static final long REST = 5 * SECOND;       // with less than BUSY
    private static final long OLD = MINUTE;            // what is known about the speed
    private static final long BLIND = MINUTE, BLIND_MOST = 16 * MINUTE;
    private static final long AGE = 60 * MS, AGE_FREE = 200 * MS; // of a datagram that waits

    /** What the shared connections of all laptops have stored here. */
    final AtomicInteger stored = new AtomicInteger();

    private final Line line;
    private final Receipts receipts;
    private final LongSupplier clock;
    private volatile boolean closed;

    private double rate;                               // bytes per second, zero without a limit
    private long free;                                 // when all that was sent has left at that rate
    private long unused;                               // time in which nothing left because nobody sent
    private boolean held;                              // somebody waited for the rate since the last look
    private final long[] slot = new long[SLOTS];
    private final int[] sent = new int[SLOTS];         // bytes in the last second

    private boolean watching;
    private int watches;
    private long begun, busy, blind, silent, heard;    // see watch, zero if it never was
    private long last, late;                           // the question of the last answer, and the last late answer
    private long resumed;                              // the end of the last break
    private final long[] askedAt = new long[ASKED], took = new long[ASKED];
    private final long[] low = new long[6];            // shortest answer in each of the last periods
    private long period;
    private long open;                                 // to open the connection for the questions, zero before that
    private long nearby, near;                         // until then somebody nearer than the server may open it

    private boolean ramp;                              // no line has formed yet, so look for the speed in large steps
    private double good;                               // highest speed that formed no line
    private boolean lined;                             // there is a line
    private long since, settle, grown;
    private final Set<Upload> followed = new LinkedHashSet<>(); // that sent lately, or whose data the phone still has
    private long arrived;                              // bytes of the followed uploads that the other end confirmed
    private long left, known, datagrams;               // what left, of that from followed uploads, and over UDP
    // At each of the last looks: the time, and what had arrived and left until then.
    private final long[] at = new long[LOOKS], had = new long[LOOKS], hadLeft = new long[LOOKS], hadKnown = new long[LOOKS], hadDatagrams = new long[LOOKS], hadUnused = new long[LOOKS];
    private int looks;
    private long cut;                                  // when the speed changed for a test
    private double full;                               // the speed before the cut
    private boolean guess;                             // or a guess from what arrived
    private boolean measured;                          // good is what arrived
    private boolean halved;                            // good is just a speed at which the line stayed
    private long cutBefore;                            // the same before the last step down
    private double goodBefore, rateBefore;
    private boolean halvedBefore;
    private long shrank;                               // when the line got shorter the last time
    private long mark, fell;                           // the shortest answer so far, and when it got shorter
    private long storing;                              // since then uploads have something that does not leave
    private long still;                                // the last look during a break
    private long trusted;                              // the round trip before it got longer, until that is certain

    UploadPace(Line line) { this(line, null); }
    UploadPace(Line line, Receipts receipts) { this(line, receipts, start()); }
    UploadPace(Line line, Receipts receipts, LongSupplier clock) {
        this.line = line;
        this.receipts = receipts;
        this.clock = clock;
    }

    // Zero means never, so the clock starts far from it.
    private static LongSupplier start() {
        final long origin = System.nanoTime() - 24 * 60 * MINUTE;
        return () -> System.nanoTime() - origin;
    }

    long now() { return clock.getAsLong(); }

    @Override public void close() {
        closed = true;
        unfollow();
    }

    /** Lets go of a connection that is about to end. */
    synchronized void forget(Upload u) {
        if (u == null) return;
        u.ended = true; // Its thread may still count what it sent.
        if (!followed.remove(u)) return;
        confirm(u);
        drop(u);
    }

    private synchronized void unfollow() { for (Upload u : followed) drop(u); }

    private static void drop(Upload u) {
        if (u.receipt != null) u.receipt.close();
        u.receipt = null;
    }

    /** Only a line needs receipts, so nobody has one while no upload is running. */
    private void follow(Upload u) {
        if (u.receipt != null || u.unknown || receipts == null || closed) return;
        u.receipt = receipts.of(u.socket);
        u.confirmed = u.receipt == null ? -1 : u.receipt.bytes();
        if (u.confirmed < 0) {
            u.unknown = true;
            drop(u);
        }
    }

    private boolean confirm(Upload u) {
        long n = u.receipt == null ? -1 : u.receipt.bytes();
        if (n < 0) return false;
        arrived += n - u.confirmed;
        u.confirmed = n;
        return true;
    }

    private void collect(long now) {
        for (Iterator<Upload> i = followed.iterator(); i.hasNext(); ) {
            Upload u = i.next();
            boolean sure = confirm(u);
            if (now - u.used < (sure ? REST : OLD) || sure && !u.receipt.all()) continue;
            i.remove();
            drop(u);
        }
    }

    private void use(long now, Upload u, int n) {
        if (u != null && u.ended) return;
        left += n;
        if (u == null) return;
        if (u == DATAGRAMS) {
            datagrams += n;
            return;
        }
        u.used = now;
        if (u.receipt != null) known += n;
        else if (followed.size() < FOLLOWED || followed.contains(u)) {
            followed.add(u);
            if (watching) follow(u); // This part may be confirmed already.
        }
    }

    /** Books n bytes and returns when they may leave. */
    synchronized long reserve(long now, int n) {
        if (rate == 0 || !watching) return now;
        long at = book(now, (double) n);
        if (at > now) held = true;
        return at;
    }

    /** Counts n bytes that did not wait, or gives unused bytes back. */
    synchronized void book(long now, int n) {
        if (rate == 0 || !watching) return;
        book(now, (double) n);
        // A burst of new flows must not stop the others for long.
        free = Math.min(free, now + DEBT);
    }

    private long book(long now, double n) {
        long at = Math.max(free, now - SLACK);
        unused += at - free;
        free = at + (long) (n / rate * SECOND);
        return at;
    }

    /** Holds the thread of a connection until its next n bytes may leave. The first part of it never waits. Tell what left afterwards. */
    void pass(long before, int n) throws IOException {
        long now = now();
        if (before < TURN) book(now, n);
        else sleep(reserve(now, n));
    }

    /** A UDP flow with a connection of its own. It takes turns like the streams of a laptop. */
    final class Flow {
        private long turn, since; // the booked turn, zero without one, and the start of this second
        private int paid;         // bytes that it may still send

        /** Whether these bytes may leave now. Otherwise the datagram gets lost, because an old one helps nobody. */
        boolean admit(int n) throws IOException {
            long now = now();
            if (since == 0 || now - since > SECOND) {
                // A small flow does not wait.
                since = now;
                book(now, Math.max(TURN - paid, 0));
                paid = Math.max(paid, TURN);
            }
            if (paid <= 0) {
                if (turn == 0) turn = reserve(now, TURN);
                if (turn - now > AGE) return false;
                sleep(turn);
                turn = 0;
                paid += TURN;
            }
            paid -= n;
            return true;
        }

        /** Gives back what it did not use. */
        void end() { book(now(), -Math.max(paid, 0) - (turn != 0 ? TURN : 0)); }
    }

    private void sleep(long until) throws IOException {
        for (long wait; (wait = until - now()) > 0; ) {
            try { Thread.sleep(wait / MS + 1); }
            catch (InterruptedException stopped) {
                Thread.currentThread().interrupt();
                throw new java.io.InterruptedIOException();
            }
        }
    }

    /** How long a datagram may wait. An app inside a VPN sees that time in every round trip. */
    synchronized long age() { return rate != 0 && watching ? AGE : AGE_FREE; }

    /** The current limit in bytes per second, zero without one. */
    synchronized long limit() { return (long) rate; }

    /** Counts what left, and starts to watch the line if that is a lot. */
    void left(long now, int n, Upload u) {
        if (line == null || closed || !count(now, n, u)) return;
        Thread watch = new Thread(this::watch, "zRelay-pace");
        watch.setDaemon(true);
        watch.start();
    }

    /** Whether receipts tell what arrived in about the last second. */
    private boolean known(long now) {
        int k = before(now - SECOND);
        return k >= 0 && known - hadKnown[k] >= MOSTLY * (left - hadLeft[k]);
    }

    /** What the network carried away in about the last second, in bytes per second. */
    private double carried(long now, double speed) {
        for (int i = Math.max(looks - at.length, 0); i < looks; i++) {
            int k = i % at.length;
            if (now - at[k] > SECOND + 50 * MS || now - at[k] < 300 * MS) continue;
            long all = left - hadLeft[k];
            if (known - hadKnown[k] >= MOSTLY * all) return (arrived - had[k]) * (double) SECOND / (now - at[k]);
            // UDP leaves as fast as it may, so there is no better guess than a little less.
            return datagrams - hadDatagrams[k] > all / 2 ? speed * .8 : speed;
        }
        return speed;
    }

    synchronized boolean count(long now, int n, Upload u) {
        use(now, u, n);
        long s = now / TICK;
        int i = (int) (s % SLOTS);
        if (slot[i] != s) {
            slot[i] = s;
            sent[i] = 0;
        }
        sent[i] += n;
        if (watching || now < blind || speed(now) < BUSY) return false;
        // The network may be faster than at the end of the last upload.
        ramp = true;
        good = rate == 0 || now - busy > OLD ? Math.max(good, FIRST) : good;
        rate = good;
        free = now;
        unused = 0;
        looks = 0;
        watching = true;
        watches++;
        for (Upload f : followed) follow(f);
        heard = open = last = late = resumed = still = trusted = storing = mark = fell = shrank = 0;
        begun = busy = since = now;
        lined = held = false;
        forget();
        return true;
    }

    /** What left in the last second. */
    private double speed(long now) {
        double sum = 0;
        for (int i = 0; i < SLOTS; i++) if (now / TICK - slot[i] < SLOTS) sum += sent[i];
        return sum;
    }

    private void forget() {
        java.util.Arrays.fill(askedAt, 0);
        java.util.Arrays.fill(took, 0);
    }

    /** Drops the questions that nobody will answer any more. */
    private void drop() {
        int to = ASKED;
        for (int i = ASKED - 1; i >= 0; i--) if (took[i] != 0) {
            askedAt[--to] = askedAt[i];
            took[to] = took[i];
        }
        java.util.Arrays.fill(askedAt, 0, to, 0);
        java.util.Arrays.fill(took, 0, to, 0);
    }

    synchronized void ask(long now) {
        System.arraycopy(askedAt, 1, askedAt, 0, ASKED - 1);
        System.arraycopy(took, 1, took, 0, ASKED - 1);
        askedAt[ASKED - 1] = now;
        took[ASKED - 1] = 0;
    }

    synchronized void answer(long asked, long now) {
        // A line keeps two questions as far apart as they were asked. If the answers
        // come together, the radio had stopped, and only the newest one counts.
        if (last != 0 && now - heard < (asked - last) / 4) remove(last);
        last = asked;
        if (heard != 0 && now - heard > BREAK) resumed = now;
        heard = now;
        silent = 0;
        long time = Math.max(now - asked, 1);
        for (int i = 0; i < ASKED; i++) if (askedAt[i] == asked) took[i] = time;
        long base = base(now);
        if (base != 0 && time - base >= LONG) late = now;
        long p = now / PERIOD;
        for (long i = 0; i < Math.min(p - period, low.length); i++) low[(int) ((p - i) % low.length)] = 0;
        period = p;
        int i = (int) (p % low.length);
        if (low[i] == 0 || time < low[i]) low[i] = time;
        if (mark == 0) mark = time;
        else if (time < mark - 2 * SLACK) {
            mark = time;
            fell = now;
        }
    }

    private void remove(long asked) {
        for (int i = 0; i < ASKED; i++) if (askedAt[i] == asked) {
            System.arraycopy(askedAt, 0, askedAt, 1, i);
            System.arraycopy(took, 0, took, 1, i);
            askedAt[0] = 0;
            return;
        }
    }

    /** Nobody answers what was asked on the last connection. That must not look like a line. */
    synchronized void lost() { drop(); }

    /** Whether a new connection may replace the one in use. In a long line it would get no answer for a while. */
    synchronized boolean renews() { return !lined; }

    /** Takes the time to open the connection for the questions. */
    synchronized void opened(long time) {
        drop();
        open = Math.max(time, 1);
    }

    /**
     * The round trip without a line, zero before the first answer. A line that was
     * there before the first question makes all answers late. The connection opened
     * faster then, because phones send that packet first.
     */
    private long base(long now) {
        long base = lowest();
        return open != 0 && base - open >= LONG && now > nearby ? open : base;
    }

    private long lowest() {
        long base = 0;
        for (long l : low) if (l != 0 && (base == 0 || l < base)) base = l;
        return base;
    }

    /**
     * The shortest time that one of the last n questions waited in line, or -1. One
     * late answer is the radio. A line makes them all late. A question without an
     * answer counts from the moment it is late, but only while late answers come: a
     * line moves, and a radio that stopped does not.
     */
    private long queued(long now, int n) {
        long base = base(now), wait = Long.MAX_VALUE;
        if (base == 0) return -1;
        for (int i = ASKED - 1; i >= 0 && n > 0; i--) {
            if (askedAt[i] == 0) return -1;
            long time = took[i];
            if (time == 0 && ((time = now - askedAt[i]) < base + LONG || now - late > FRESH)) continue;
            wait = Math.min(wait, time - base);
            n--;
        }
        return n == 0 ? Math.max(wait, 0) : -1;
    }

    /** Whether an answer came to a question that was asked since then. Only that one can tell what a change did. */
    private boolean told(long then) {
        for (int i = 0; i < ASKED; i++) if (took[i] != 0 && askedAt[i] >= then) return true;
        return false;
    }

    /** Whether there was no break since then. */
    private boolean calm(long then) { return (still == 0 || still < then) && (resumed == 0 || resumed < then); }

    /** Lets the line get empty, for a moment only. */
    private void slow(long now, long wait) {
        good = Math.max(good, LEAST);
        rate = Math.max(good * .5, LEAST);
        cut = now;
        settle = now + base(now) + wait + SLACK + TICK / 2; // What left before has arrived then.
    }

    /** The last look before that time, or -1 if nobody remembers. */
    private int before(long time) {
        for (int i = looks - 1; i >= Math.max(looks - LOOKS, 0); i--) if (at[i % LOOKS] <= time) return i % LOOKS;
        return -1;
    }

    /** The first look after that time, or -1 before there is one. */
    private int after(long time) {
        int found = -1;
        for (int i = looks - 1; i >= Math.max(looks - LOOKS, 0) && at[i % LOOKS] >= time; i--) found = i % LOOKS;
        return found;
    }

    /** The shortest or the longest of the last round trips, with those that are still on their way. */
    private long lately(long now, boolean longest) {
        long found = longest ? 0 : Long.MAX_VALUE;
        for (int i = ASKED - 1, n = 8; i >= 0 && n > 0 && askedAt[i] != 0; i--) {
            if (took[i] != 0) n--;
            long time = took[i] != 0 ? took[i] : longest ? now - askedAt[i] : Long.MAX_VALUE;
            found = longest ? Math.max(found, time) : Math.min(found, time);
        }
        return found;
    }

    // Whatever leaves is confirmed one round trip later. So the bytes that arrived
    // between two moments are compared with those that left one round trip earlier.
    // Answers take a little longer now and then: "surely" counts only what had the
    // time to arrive, "at most" counts everything that may have arrived.

    /** At full speed everything has to arrive too. Otherwise it was a line after all. */
    private void verify(long now) {
        if (!calm(cut)) cut = now;
        long shortest = lately(now, false), end = now - lately(now, true) - SLACK - TICK / 2;
        int first = after(cut), last = before(end), start = shortest == Long.MAX_VALUE ? -1 : before(cut + shortest);
        if (now - cut > PATIENCE) trusted = 0; // Too little to tell. The round trip without uploads is known by now.
        if (first < 0 || last < 0 || start < 0 || at[last] - at[first] < SECOND) return;
        long surely = hadKnown[last] - hadKnown[first], came = arrived - had[start];
        boolean stored = storing != 0 && storing <= at[first]; // Datagrams take all the turns then.
        if (surely < 4 * TURN && !stored) return;
        long usual = trusted;
        trusted = 0;
        // At half of a speed that was measured, a line gets shorter for certain. Before
        // that, uploads that the network holds up are a sign of one. A slow server
        // holds them up too, so this counts only once.
        if (surely < 4 * TURN || surely < MOSTLY * (hadLeft[last] - hadLeft[first])) {
            if (guess || !stored) return;
        } else if (came > .8 * surely && (guess || !stuck(now))) return;
        java.util.Arrays.fill(low, 0);
        low[(int) (period % low.length)] = usual;
        lined = true;
        ramp = false;
        since = now;
        good = full = Math.max(Math.max(came * (double) SECOND / (now - at[start]), carried(now, speed(now))), LEAST);
        guess = true;
        halved = false;
        measured = known(now);
        slow(now, Math.max(queued(now, 6), 0));
    }

    /** The most of the followed uploads that can have arrived since that look, or -1 if nobody remembers. */
    private long most(long now, int start, long shortest, long longest) {
        int from = before(at[start] - longest), to = shortest == Long.MAX_VALUE ? -1 : after(now - shortest);
        return from < 0 || to < 0 ? -1 : hadKnown[to] - hadKnown[from];
    }

    /**
     * The line is still there at a lower speed. Either the network is even slower,
     * or it is no line and the way got longer. As long as neither is certain, the
     * speed goes down step by step, because a line must not stay.
     */
    private void doubt(long now, long wait) {
        long shortest = lately(now, false), longest = lately(now, true) + SLACK + TICK / 2, drift = drift();
        // What was stored during a break leaves first.
        long begin = Math.max(cut, Math.max(still, resumed));
        int start = after(begin);
        if (start >= 0 && now - at[start] >= TELL) {
            long all = left - hadLeft[start], sure = known - hadKnown[start], came = arrived - had[start], most = most(now, start, shortest, longest);
            // While there is a line, what arrives is the speed of the network. There is one if
            // it holds the uploads up, if it gets longer, or if more arrives than left.
            boolean certain = stuck(now) || drift >= LONG && came < .9 * sure || most >= 0 && came > 1.1 * most + TURN;
            if (certain && Math.max(sure, came) >= MOSTLY * all) {
                measured(now, wait, start);
                return;
            }
        }
        // A line gets shorter below the speed of the network. That may take a while.
        if (drift != UNKNOWN && drift <= -SHORT) {
            shrank = now;
            return;
        }
        boolean steady = drift != UNKNOWN && now - shrank > 2 * longest + HOLD / 2;
        // Such a long round trip is a line, but maybe not of these uploads. Theirs gets
        // shorter at the lowest speed, or more arrives than left.
        if (shortest > FAR) steady &= rate <= LEAST && now - Math.max(cut, shrank) > longest + GIVE_UP + hidden() && !drains(now);
        start = steady ? after(begin + longest) : -1; // Everything since then left at this speed.
        long most = start < 0 ? -1 : most(now, start, shortest, longest);
        if (most >= 0) {
            int from = before(at[start] - longest), to = after(now - shortest), first = after(at[start] - shortest), last = before(now - longest);
            long all = hadLeft[to] - hadLeft[from], udp = hadDatagrams[to] - hadDatagrams[from], came = arrived - had[start];
            long surely = first < 0 || last < 0 ? 0 : hadKnown[last] - hadKnown[first];
            boolean told = now - at[start] >= TELL, old = came > 1.1 * most + TURN; // The phone still sends what it had stored.
            if (told && old && most >= MOSTLY * all) {
                measured(now, wait, start);
                return;
            }
            // All that leaves arrives, and the line does not get shorter. So it is none.
            if (told && !old && most >= MOSTLY * all && surely >= Math.max(.7 * most, 8 * TURN) && came >= .8 * surely - TURN) {
                farther(now);
                return;
            }
            // Nobody confirms datagrams, but a line of them gets shorter at some speed.
            if ((told || most == 0 && now - at[start] >= HOLD) && !old && rate <= LEAST && udp > 0 && most + udp >= MOSTLY * all) {
                farther(now);
                return;
            }
        }
        // With receipts it takes a little longer until something is certain.
        int then = before(cut);
        long sure = then < 0 ? 0 : known - hadKnown[then];
        boolean receipts = sure > 0 && sure >= MOSTLY * (left - hadLeft[then]);
        // One step has to show first. In a very long line that takes too long.
        long seen = Math.min(longest, Math.max(SECOND, 2 * base(now)));
        if (now - Math.max(cut, shrank) < seen + (receipts ? TELL + SECOND : HOLD)) return;
        if (steady && now - since > GIVE_UP && (storing == 0 || now - storing < TELL)) farther(now);
        else if (rate > LEAST) {
            cutBefore = cut;
            goodBefore = good;
            rateBefore = rate;
            halvedBefore = halved;
            good = .85 * rate;
            halved = true;
            slow(now, wait);
        }
    }

    /** Whether uploads that the phone had stored leave. */
    private boolean drains(long now) {
        int k = after(now - GIVE_UP);
        return k >= 0 && arrived - had[k] > 1.1 * (known - hadKnown[k]) + TURN;
    }

    /** How long uploads without a receipt may need at the lowest speed to send what the phone has stored. */
    private long hidden() {
        long n = 0;
        for (Upload u : followed) if (u.receipt == null) n++;
        return (long) (n * STORED / (LEAST / 2) * SECOND);
    }

    /** What arrived since that look is the speed of the network. */
    private void measured(long now, long wait, int start) {
        good = full = Math.max((arrived - had[start]) * (double) SECOND / (now - at[start]), LEAST);
        guess = measured = true;
        halved = false;
        slow(now, wait);
    }

    /** How much later the last answers came than those a second before. */
    private long drift() {
        long newest = 0, before = Long.MAX_VALUE, lately = Long.MAX_VALUE;
        for (int i = ASKED - 1, n = 0; i >= 0; i--) {
            if (took[i] == 0) continue;
            if (n == 0) newest = askedAt[i];
            if (n < 3) lately = Math.min(lately, took[i]);
            else if (n == 3 && newest - askedAt[i] < SECOND) continue;
            else before = Math.min(before, took[i]);
            if (++n == 6) return lately - before;
        }
        return UNKNOWN;
    }

    /**
     * The speed of the network, if the line that was there at the last cut got
     * empty since then, or zero. It got shorter by what the network carried away
     * beyond the speed of the uploads.
     */
    private double drained(long now) {
        long base = base(now), wait = -1;
        for (int i = 0; i < ASKED; i++) {
            if (took[i] == 0 || askedAt[i] < cut) continue;
            if (wait < 0) wait = took[i] - base;
            else if (took[i] - base < SHORT) {
                double part = (double) wait / (askedAt[i] - cut);
                return wait < LONG || part > .95 ? 0 : rate / (1 - part);
            }
        }
        return 0;
    }

    /**
     * Whether the line was gone already at the last step down. On a long way that
     * shows only a round trip later, so the step can come first. Only the questions
     * from before the step tell: an answer can be late for many reasons, but never
     * early, and the step itself makes the later ones faster.
     */
    private boolean needless(long now) {
        long base = base(now), found = Long.MAX_VALUE;
        for (int i = ASKED - 1, n = 0; i >= 0 && n < 3; i--) {
            if (took[i] == 0 || askedAt[i] >= cut) continue;
            if (cut - askedAt[i] > 5 * TICK) break;
            found = Math.min(found, took[i] - base);
            n++;
        }
        return found < SHORT;
    }

    /** Whether an upload has something that did not leave the phone. */
    private boolean stores() {
        for (Upload u : followed) if (u.receipt != null && u.receipt.waits()) return true;
        return false;
    }

    /** Whether the network, not the pace, holds the uploads up. */
    private boolean stuck(long now) {
        int from = before(now - HOLD), to = (looks - 1) % LOOKS;
        return storing != 0 && from >= 0 && at[from] >= storing && hadUnused[to] - hadUnused[from] > (at[to] - at[from]) / 20;
    }

    /** Takes the round trip as it is now for one without a line. */
    private void farther(long now) {
        trusted = base(now);
        cut = now;
        if (open != 0 && lowest() - open >= LONG) {
            near = Math.min(Math.max(2 * near, NEARBY), NEARBY_MOST);
            nearby = now + near;
        }
        java.util.Arrays.fill(low, 0);
        mark = 0;
        open = 0; // It belongs to the shorter way.
        lined = false;
        ramp = guess;
        since = now;
        rate = good = Math.max(full, LEAST);
    }

    /** Sets the speed. It returns false if there is nothing to watch. */
    synchronized boolean steer(long now) {
        collect(now);
        double speed = speed(now);
        if (heard != 0 && now - heard > BREAK) still = now;
        at[looks % at.length] = now;
        had[looks % at.length] = arrived;
        hadLeft[looks % at.length] = left;
        hadKnown[looks % at.length] = known;
        hadDatagrams[looks % at.length] = datagrams;
        hadUnused[looks++ % at.length] = unused + Math.max(now - SLACK - free, 0);
        boolean waited = held;
        held = false;
        if (!stores()) storing = 0;
        else if (storing == 0) storing = now;
        if (waited || speed >= BUSY) busy = now;
        else if (now - busy > REST) return watching = false;
        // Without answers there is nothing to go by. After a break in the network
        // the next watch starts at once, and a server that is gone does not matter.
        if (heard == 0 && (now - begun > DEAD || open == 0 && now - begun > QUIET)) {
            silent = Math.min(Math.max(2 * silent, BLIND), BLIND_MOST);
            blind = now + silent;
            rate = 0;
            return watching = false;
        }
        if (heard != 0 && now - heard > DEAD) {
            rate = 0;
            return watching = false;
        }
        long wait = queued(now, 6);
        // What the phone stored during a break leaves first.
        if (resumed != 0 && now - resumed < BREAK) return true;
        if (wait >= LONG || lined && wait >= SHORT && now - cut > 2 * TELL) {
            if (lined) doubt(now, wait);
            else {
                lined = true;
                ramp = false;
                since = now;
                full = good;
                guess = halved = false;
                measured = known(now);
                // While there is a line, the network carries away just what it can.
                double most = carried(now, speed);
                // Shortly after a break the speed tells nothing about the network.
                if (most > 0 && calm(now - SECOND - BREAK)) good = Math.min(good, most);
                slow(now, wait);
            }
            return true;
        }
        if (trusted != 0) verify(now);
        if (lined && (now < settle || fell != 0 && now - fell < SECOND / 2)) return true;
        wait = queued(now, 3);
        if (wait < 0 || wait >= SHORT) return true;
        if (lined) {
            if (halved && needless(now)) {
                cut = cutBefore;
                good = goodBefore;
                rate = rateBefore;
                halved = halvedBefore;
            }
            // After more than one cut the speed is a guess, so look for it again.
            ramp = now - since > 2 * SETTLE;
            if (halved || ramp && !measured) {
                double network = drained(now);
                // Uploads that were stored make it look slower than it is.
                ramp = network == 0;
                good = network == 0 ? rate : Math.max(rate, Math.min(full, network));
            }
            lined = false;
            since = now;
            rate = good;
            if (now > nearby) near = 0;
        } else if (waited && told(grown)) {
            good = Math.max(good, speed);
            // Feel the way at first. Later the network may have become faster.
            double step = ramp ? .15 : Math.min(.002 * Math.pow(2, (double) (now - since) / SECOND), .15);
            rate = Math.min(rate * (1 + step), 2 * good);
            grown = now;
        }
        return true;
    }

    /** Asks one question after the other while an upload is running. */
    private void watch() {
        int mine = current();
        try (Questions questions = new Questions()) {
            while (!closed && steer(now())) questions.round();
        } catch (IOException | RuntimeException failed) {
            // Without a selector there is nothing to go by, and no limit.
        } finally {
            ended(now(), mine);
        }
    }

    /** The number of this watch. */
    synchronized int current() { return watches; }

    /** A watch ended. The next one may be running already. */
    synchronized void ended(long now, int watch) {
        if (watch != watches) return;
        unfollow();
        if (!watching) return;
        watching = false;
        rate = 0;
        blind = now + BLIND;
    }

    private final class Questions implements Closeable {
        private final Selector selector = Selector.open();
        private final Map<Integer, Long> asked = new HashMap<>(); // without an answer
        private final ByteBuffer input = ByteBuffer.allocate(4096);
        private SocketChannel server, next; // the connection in use, and a new one that is not open yet
        private long dialed;
        private int id = ThreadLocalRandom.current().nextInt(1 << 16);

        Questions() throws IOException {}

        void round() throws IOException {
            long now = now();
            // A new connection now and then tells again how long the round trip is without a line.
            if (next != null && now - dialed > QUIET) next = drop(next);
            if (next == null && now - dialed > (server == null ? SECOND : RENEW) && (server == null || renews())) dial(now);
            if (server != null) ask(now);
            // On a slow network a piece of an upload takes as long as this. In step with
            // the pieces every question would wait for one, and look like a line.
            long until = now + TICK + ThreadLocalRandom.current().nextLong(TICK / 2);
            for (long left; (left = until - now()) > 0 && !closed; ) {
                selector.select(Math.max(1, left / MS));
                selector.selectedKeys().clear();
                if (next != null) connect();
                if (server != null) listen();
            }
        }

        private void dial(long now) {
            dialed = now;
            try {
                next = line.open();
                next.configureBlocking(false);
                next.register(selector, SelectionKey.OP_CONNECT);
            } catch (IOException | RuntimeException failed) {
                next = drop(next);
            }
        }

        private void connect() {
            try {
                if (!next.finishConnect()) return;
                opened(now() - dialed);
                drop(server);
                server = next;
                next = null;
                asked.clear();
                input.clear();
                server.keyFor(selector).interestOps(SelectionKey.OP_READ);
            } catch (IOException | RuntimeException failed) {
                next = drop(next);
            }
        }

        // The start of authority of the DNS root is the shortest question there is.
        private void ask(long now) {
            ByteBuffer b = ByteBuffer.allocate(19);
            b.putShort((short) 17).putShort((short) id).put(new byte[]{1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 6, 0, 1}).flip();
            asked.put(id, now);
            id = id + 1 & 65535;
            UploadPace.this.ask(now);
            try {
                if (server.write(b) != 19) throw new IOException("The questions wait");
            } catch (IOException failed) {
                hangUp();
            }
        }

        private void listen() {
            try {
                int n = server.read(input);
                if (n == 0) return;
                if (n < 0) throw new IOException("The server hung up");
                long now = now();
                input.flip();
                while (input.remaining() >= 4) {
                    int size = input.getShort(input.position()) & 65535;
                    if (size < 12 || size > input.capacity() - 2) throw new IOException("Not an answer");
                    if (input.remaining() < size + 2) break;
                    Long at = asked.remove(input.getShort(input.position() + 2) & 65535);
                    input.position(input.position() + 2 + size);
                    if (at != null) answer(at, now);
                }
                input.compact();
            } catch (IOException failed) {
                hangUp();
            }
        }

        private void hangUp() {
            server = drop(server);
            lost();
        }

        private SocketChannel drop(SocketChannel c) {
            if (c != null) try { c.close(); } catch (IOException ignored) {}
            return null;
        }

        @Override public void close() throws IOException {
            drop(server);
            drop(next);
            selector.close();
        }
    }
}
