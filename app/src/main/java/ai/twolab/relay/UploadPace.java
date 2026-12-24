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
        @Override void close();
    }

    /** Looks at a connection from the side, or returns null. The connection ends only after both are closed. */
    interface Receipts { Receipt of(Socket upload); }

    /** A TCP upload that waits for its turns. End it with forget. */
    static final class Upload {
        private final Socket socket;
        private Receipt receipt;
        private long confirmed, used;
        private boolean ended;
        Upload(Socket socket) { this.socket = socket; }
    }

    /** All uploads over UDP. The phone stores nothing of them, and nobody confirms them. */
    static final Upload DATAGRAMS = new Upload(null);

    private static final long MS = 1_000_000, SECOND = 1000 * MS, MINUTE = 60 * SECOND;
    static final int TURN = 16 * 1024;                 // what a stream sends at a time
    private static final long TICK = 100 * MS;         // between two questions at least
    private static final int SLOTS = 10;               // one second
    private static final int ASKED = 30;
    private static final long PERIOD = 10 * SECOND;
    private static final int BUSY = 64 * 1024;         // bytes in one second. Less than this forms no line.
    private static final double FIRST = 1024 * 1024;   // bytes per second
    private static final double LEAST = 80 * 1024;     // more than BUSY, so that an upload at this speed is watched
    private static final long LONG = 60 * MS;          // a line of this length is too long
    private static final long SHORT = 30 * MS;         // up to this length there is room for more
    private static final long SLACK = 5 * MS;          // a timer may be this late
    private static final long DEBT = SECOND;           // sent ahead of the line
    private static final long SETTLE = 1500 * MS;
    private static final long TELL = 1500 * MS;        // enough to tell a longer way from a line
    private static final long TELL_DATAGRAMS = 800 * MS; // for each step down
    private static final long GIVE_UP = 30 * SECOND;   // if nobody confirms the uploads
    private static final double MOSTLY = .8;           // so much of what left has to be known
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
    private long wasLeft, wasKnown, wasDatagrams;      // at the start of this measurement
    private final long[] at = new long[32], had = new long[32], hadLeft = new long[32], hadKnown = new long[32], hadDatagrams = new long[32]; // at each of the last looks
    private int looks;
    private long measured;                             // start of this measurement
    private long from;                                 // arrived at that time
    private double full;                               // the speed before the cut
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
        if (u.receipt != null || receipts == null || closed || (u.receipt = receipts.of(u.socket)) == null) return;
        u.confirmed = u.receipt.bytes();
        if (u.confirmed < 0) drop(u);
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
            if (now - u.used < REST || sure && !u.receipt.all()) continue;
            i.remove();
            drop(u);
        }
    }

    private void use(long now, Upload u, int n) {
        left += n;
        if (u == null || u.ended) return;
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
        watching = true;
        watches++;
        for (Upload f : followed) follow(f);
        heard = open = last = late = resumed = still = trusted = 0;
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
    synchronized void lost() { forget(); }

    /** Takes the time to open the connection for the questions. */
    synchronized void opened(long time) {
        forget();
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
        measured = 0;
        settle = now + base(now) + wait + SLACK + TICK / 2; // What left before has arrived then.
    }

    /** At full speed everything has to arrive too. Otherwise it was a line after all. */
    private void verify(long now) {
        if (now < settle) return;
        if (measured == 0 || !calm(measured)) {
            measure(now);
            return;
        }
        if (now - measured < SECOND || left - wasLeft < TURN) return;
        long before = trusted, sure = known - wasKnown;
        trusted = 0;
        if (sure < MOSTLY * (left - wasLeft) || arrived - from > .75 * sure) return;
        java.util.Arrays.fill(low, 0);
        low[(int) (period % low.length)] = before;
        lined = true;
        ramp = false;
        since = now;
        good = full = (arrived - from) * (double) SECOND / (now - measured);
        slow(now, Math.max(queued(now, 6), 0));
    }

    private void measure(long now) {
        measured = now;
        from = arrived;
        wasLeft = left;
        wasKnown = known;
        wasDatagrams = datagrams;
    }

    /** The line is still there at a lower speed, so it may not be the line of these uploads. */
    private void doubt(long now, long wait) {
        if (now < settle) return;
        if (measured == 0 || !calm(measured)) {
            if (calm(now - 2 * base(now))) measure(now);
            return;
        }
        long took = now - measured;
        if (took < TELL_DATAGRAMS || heard < measured) return;
        long all = left - wasLeft, sure = known - wasKnown, udp = datagrams - wasDatagrams;
        if (all < TURN) return;
        if (sure >= MOSTLY * all) {
            if (took < TELL) return;
            double most = (arrived - from) * (double) SECOND / took;
            if (most > .8 * rate && most < 1.25 * rate) {
                // All that leaves arrives, and it is not faster at half the speed. So
                // the way got longer.
                farther(now);
                return;
            }
            // The phone still sends old data, or the network cannot even carry this much.
            good = full = Math.max(most, LEAST);
        } else if (sure + udp >= MOSTLY * all) {
            // A line of datagrams gets shorter at some speed. The phone has no old ones.
            if (rate <= LEAST) {
                farther(now);
                return;
            }
            good = rate;
        } else {
            if (took < TELL) return;
            if (now - since > GIVE_UP) {
                farther(now);
                return;
            }
            good *= .7;
        }
        slow(now, wait);
    }

    /** Takes the round trip as it is now for one without a line. */
    private void farther(long now) {
        trusted = base(now);
        settle = now + 2 * trusted + LONG;
        measured = 0;
        if (open != 0 && lowest() - open >= LONG) {
            near = Math.min(Math.max(2 * near, NEARBY), NEARBY_MOST);
            nearby = now + near;
        }
        java.util.Arrays.fill(low, 0);
        lined = false;
        since = now;
        good = full;
        rate = good;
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
        hadDatagrams[looks++ % at.length] = datagrams;
        boolean waited = held;
        held = false;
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
        if (wait >= LONG) {
            if (lined) doubt(now, wait);
            else {
                lined = true;
                ramp = false;
                since = now;
                full = good;
                // While there is a line, the network carries away just what it can.
                double most = carried(now, speed);
                // Shortly after a break the speed tells nothing about the network.
                if (most > 0 && calm(now - SECOND - BREAK)) good = Math.min(good, most);
                slow(now, wait);
            }
            return true;
        }
        if (trusted != 0) verify(now);
        if (lined && now < settle) return true;
        wait = queued(now, 3);
        if (wait < 0 || wait >= SHORT) return true;
        if (lined) {
            // After more than one cut the speed is a guess, so look for it again.
            ramp = now - since > 2 * SETTLE;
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
            if (next == null && now - dialed > (server == null ? SECOND : RENEW)) dial(now);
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
