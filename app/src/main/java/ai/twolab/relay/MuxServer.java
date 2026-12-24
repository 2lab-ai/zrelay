package ai.twolab.relay;

import java.io.Closeable;
import java.io.IOException;
import java.net.DatagramSocket;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.PortUnreachableException;
import java.net.Socket;
import java.net.SocketAddress;
import java.nio.ByteBuffer;
import java.nio.channels.*;
import java.util.ArrayDeque;
import java.util.HashMap;
import java.util.Iterator;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;

import static ai.twolab.relay.MuxProtocol.*;

/**
 * One owner thread and selector per carrier. TCP streams own their channel.
 * UDP streams can share one bound channel while retaining individual budgets,
 * queues, idle deadlines and exact reply endpoints.
 */
final class MuxServer implements Closeable {
    interface Connector {
        SocketChannel tcp(InetAddress address, int port) throws IOException;
        // Validate every destination, including the selected network's NAT64
        // prefix, even when this source already has a socket.
        UdpRoute udp(InetAddress address, int port) throws IOException;
    }

    interface UdpBind {
        void bind(DatagramSocket socket) throws IOException;
        /** Returns zero while the network takes no more. */
        default int send(DatagramChannel channel, ByteBuffer b, SocketAddress peer) throws IOException {
            return channel.send(b, peer);
        }
    }

    static final class UdpRoute {
        final Object network;
        final InetSocketAddress peer;
        final UdpBind binder;

        UdpRoute(Object network, InetSocketAddress peer, UdpBind binder) {
            this.network = network;
            this.peer = peer;
            this.binder = binder;
        }
    }

    private static final class UdpSource {
        final Object network;
        final int token, family;

        UdpSource(Object network, int token, int family) {
            this.network = network;
            this.token = token;
            this.family = family;
        }

        @Override public int hashCode() { return (network.hashCode() * 31 + token) * 31 + family; }

        @Override public boolean equals(Object other) {
            if (!(other instanceof UdpSource)) return false;
            UdpSource s = (UdpSource) other;
            return s.token == token && s.family == family && s.network.equals(network);
        }
    }

    private static final int MAX_PENDING = 16 * 1024 * 1024;
    private static final int MAX_STORED = 64 * 1024 * 1024; // of all carriers together
    private static final int SMALL = 4096;                  // pieces up to this size share one buffer
    private static final int MAX_QUEUE = 16384;
    private static final int MAX_CONNECTING = 2048;
    private static final int MAX_WAITING_UDP = 256; // datagrams of one stream
    private static final int MAX_WAITING_TCP = 4096; // pieces of one stream, next to its credit in bytes
    private static final int MAX_SERVED = 1024 * 1024; // sent from the line before the others get a look
    private static final long SECOND = TimeUnit.SECONDS.toNanos(1);

    private final SocketChannel carrier;
    private final Selector selector;
    private final Connector connector;
    private final LocalProxy.Gate gate;
    private final String ip;
    private final Semaphore permits;
    private final LocalProxy.Progress progress;
    private final Runnable activity;
    private final UploadPace pace;
    // Streams that sent their first part and wait for their next turn.
    private final ArrayDeque<Stream> line = new ArrayDeque<>();
    private long turn;  // of this carrier, zero if it booked none
    private int paid;   // bytes that it may still send
    private final CreditTuner tuner;
    private boolean large;
    private int spent;  // see Stream.count
    private final Map<Integer, Stream> streams = new HashMap<>();
    private final Map<UdpSource, UdpSocket> sources = new HashMap<>();
    private final ByteBuffer input = ByteBuffer.allocate(128 * 1024);
    private final ByteBuffer scratch = ByteBuffer.allocate(UDP_SIZE + 1);
    private final ArrayDeque<ByteBuffer> output = new ArrayDeque<>();
    private int lastID, pending, queued, connecting, outgoing;
    private long nextSweep = System.nanoTime() + SECOND;
    private long blockedAt;
    private volatile boolean closing;

    MuxServer(Socket socket, Connector connector, LocalProxy.Gate gate, String ip,
              Semaphore permits, LocalProxy.Progress progress, UploadPace pace,
              CreditTuner tuner, Runnable activity) throws IOException {
        this.carrier = socket.getChannel();
        if (carrier == null) throw new IOException("No carrier channel");
        this.connector = connector;
        this.gate = gate;
        this.ip = ip;
        this.permits = permits;
        this.progress = progress;
        this.pace = pace;
        this.tuner = tuner;
        this.activity = activity;
        selector = Selector.open();
    }

    // The session owner can wake this worker during revocation or shutdown.
    // Only the worker mutates the stream table and returns permits.
    @Override public void close() {
        closing = true;
        selector.wakeup();
        try { carrier.close(); } catch (IOException ignored) {}
    }

    private boolean active() { return !closing && carrier.isOpen() && gate.full(ip); }

    void run(byte[] prefetched, int offset, int length) throws IOException {
        try {
            carrier.configureBlocking(false);
            SelectionKey link = carrier.register(selector, SelectionKey.OP_READ);
            input.put(prefetched, offset, length);
            boolean buffered = length != 0;
            while (active()) {
                flush();
                if (gate.exhausted() && output.isEmpty()) return;
                if (System.nanoTime() - nextSweep >= 0) expire();
                // A slow network must not grow the heap with queued origin data.
                if (full() || gate.exhausted()) {
                    if (blockedAt == 0) blockedAt = System.nanoTime();
                    if (System.nanoTime() - blockedAt > 10 * SECOND) return;
                    // Wait for receiver space only, not level-triggered upstream
                    // events. The delay is bounded and only applies to a full pipe.
                    java.util.concurrent.locks.LockSupport.parkNanos(2_000_000L);
                    continue;
                }
                blockedAt = 0;
                long wait = serve();
                // The laptop may wait for the credit, and then nothing wakes the selector.
                flush();
                link.interestOps(SelectionKey.OP_READ | (output.isEmpty() ? 0 : SelectionKey.OP_WRITE));
                if (buffered || wait == 0) selector.selectNow();
                else selector.select(Math.min(250, Math.max(1, wait / 1_000_000)));
                if (selector.selectedKeys().remove(link)) {
                    if (!link.isValid()) return;
                    if (link.isWritable()) flush();
                    if (link.isReadable()) {
                        if (carrier.read(input) < 0) return;
                        buffered = true;
                    }
                }
                if (buffered) buffered = consume();
                Iterator<SelectionKey> keys = selector.selectedKeys().iterator();
                while (keys.hasNext() && !full() && active() && !gate.exhausted()) {
                    SelectionKey key = keys.next();
                    keys.remove();
                    if (!key.isValid()) continue;
                    if (key.attachment() instanceof UdpSocket) {
                        ((UdpSocket) key.attachment()).process();
                        continue;
                    }
                    Stream s = (Stream) key.attachment();
                    try {
                        if (key.isConnectable() && s.tcp.finishConnect()) s.ready();
                        if (key.isValid() && key.isWritable()) s.push();
                        if (key.isValid() && key.isReadable() && !gate.exhausted()) s.read();
                    } catch (IOException | RuntimeException failed) {
                        s.fail(failed);
                    }
                }
            }
        } finally {
            if (large) tuner.leave();
            closing = true;
            for (Stream s : streams.values()) s.dispose();
            streams.clear();
            for (ByteBuffer b : output) {
                if (b.get(0) == DATA) gate.refundPacket(Math.min(b.remaining(), b.limit() - HEADER));
            }
            selector.close();
        }
    }

    private boolean full() { return outgoing >= 1024 * 1024 || output.size() >= 4096; }

    private void store(int n) {
        pending += n;
        pace.stored.addAndGet(n);
    }

    private void send(ByteBuffer b) {
        b.flip();
        outgoing += b.remaining();
        output.add(b);
    }

    private void signal(int type, int id) { send(frame(type, id, 0)); }

    private void flush() throws IOException {
        while (!output.isEmpty() && active()) {
            ByteBuffer b = output.element();
            int start = b.position();
            int written = carrier.write(b);
            if (written == 0) return;
            outgoing -= written;
            if (b.get(0) == DATA) {
                int n = b.position() - Math.max(HEADER, start);
                if (n > 0) gate.bytes(ip, 0, n);
            }
            if (!b.hasRemaining()) output.remove();
        }
    }

    private boolean consume() throws IOException {
        input.flip();
        int burst = 0;
        while (input.remaining() >= HEADER && active() && !gate.exhausted()) {
            if (full() || ++burst > 128) {
                input.compact();
                return true;
            }
            int start = input.position();
            int type = input.get() & 255, id = input.getInt(), size = input.getShort() & 65535;
            check(type, id, size);
            if (input.remaining() < size) {
                input.position(start);
                break;
            }
            ByteBuffer body = input.slice();
            body.limit(size);
            input.position(input.position() + size);
            if (type == OPEN_TCP || type == OPEN_UDP || type == OPEN_UDP_SOURCE) {
                if (id <= lastID) throw new IOException("Reused stream ID");
                lastID = id;
                open(type, id, body);
                continue;
            }
            Stream s = streams.get(id);
            if (type == LARGE) { if (!large) tuner.join(); large = true; continue; }
            if (type == ASK) { signal(ANSWER, id); continue; }
            if (type == ANSWER) { tuner.answer(System.nanoTime(), id); continue; }
            if (s == null) {
                if (id > lastID) throw new IOException("Unknown stream ID");
                continue; // A reset can race data and acknowledgments in flight.
            }
            if (type == RESET) { s.end(0); continue; }
            if (!s.connected) throw new IOException("Stream not ready");
            if (type == WINDOW) {
                int n = body.getInt();
                if (s.udp || n <= 0 || n > (large ? CREDIT_MOST : CREDIT) - s.sendCredit)
                    throw new IOException("Invalid credit");
                s.sendCredit += n;
                s.interests();
                continue;
            }
            if (s.fin || (type == FIN && s.udp) ||
                    (type == DATA && !s.udp && (size == 0 || size > TCP_SIZE || size > s.receiveCredit)))
                throw new IOException("Invalid stream data");
            try {
                if (type == FIN) s.fin = true;
                else if (!s.add(body)) { s.end(RESET); continue; }
                s.push();
            } catch (IOException | RuntimeException failed) {
                s.fail(failed);
            }
        }
        input.compact();
        return false;
    }

    private void open(int type, int id, ByteBuffer b) throws IOException {
        boolean shared = type == OPEN_UDP_SOURCE;
        byte[] raw = new byte[b.remaining() - (shared ? 4 : 2)];
        b.get(raw);
        int port = b.getShort() & 65535;
        if (port == 0) throw new IOException("Invalid port");
        int token = shared ? b.getShort() & 65535 : 0;
        if (shared && token == 0) throw new IOException("Invalid UDP source");
        InetAddress ipTarget = InetAddress.getByAddress(raw);
        // The connector checks the selected network's NAT64 prefix. Reject
        // nonpublic IPv4 and local/multicast v6 here before calling it.
        if ((shared && ipTarget.getAddress().length != raw.length) ||
                (ipTarget.getAddress().length == 4 && !NetworkPolicy.publicIP(ipTarget)) ||
                ipTarget.isAnyLocalAddress() || ipTarget.isLinkLocalAddress() ||
                ipTarget.isLoopbackAddress() || ipTarget.isSiteLocalAddress() ||
                ipTarget.isMulticastAddress() || !active() || gate.exhausted() ||
                !gate.local(ip) || gate.status(ip, false) != LocalProxy.State.APPROVED) {
            signal(RESET, id);
            return;
        }
        progress.request();
        if (connecting >= MAX_CONNECTING || !permits.tryAcquire()) {
            progress.fail(LocalProxy.Problem.BUSY);
            signal(BUSY, id);
            return;
        }
        Stream s = new Stream(id, type != OPEN_TCP, ipTarget, port);
        streams.put(id, s);
        try {
            if (s.udp) {
                UdpRoute route = connector.udp(ipTarget, port);
                if (!active() || gate.exhausted() || !gate.local(ip)) { s.end(RESET); return; }
                UdpSource source = shared ? new UdpSource(route.network, token, raw.length) : null;
                UdpSocket socket = shared ? sources.get(source) : null;
                if (socket == null || !socket.channel.isOpen()) {
                    socket = new UdpSocket(source, route.binder);
                    if (shared) sources.put(source, socket);
                }
                // Two live streams cannot both own the same reply endpoint.
                if (socket.peers.containsKey(route.peer)) { s.end(RESET); return; }
                s.socket = socket;
                s.peer = route.peer;
                socket.peers.put(s.peer, s);
                s.ready();
                return;
            }
            gate.asked(ipTarget);
            s.tcp = connector.tcp(ipTarget, port);
            if (!active() || gate.exhausted() || !gate.local(ip)) { s.end(RESET); return; }
            s.key = s.tcp.register(selector, 0, s);
            if (s.tcp.isConnected()) s.ready();
            else {
                connecting++;
                s.connecting = true;
                s.key.interestOps(SelectionKey.OP_CONNECT);
            }
        } catch (IOException | RuntimeException failed) {
            s.fail(failed);
        }
    }

    /** A refusal comes from the other end, so the internet works. */
    private static boolean refused(Throwable e) {
        for (Throwable cause = e; cause != null; cause = cause.getCause()) {
            String message = cause.getMessage();
            if (message != null && (message.contains("ECONNREFUSED") || message.contains("Connection refused"))) return true;
        }
        return false;
    }

    static boolean resourcePressure(Throwable e) {
        for (Throwable cause = e; cause != null; cause = cause.getCause()) {
            String message = cause.getMessage();
            if (message != null && (message.contains("EMFILE") || message.contains("ENFILE")
                    || message.contains("Too many open files") || message.contains("EADDRNOTAVAIL")
                    || message.contains("Cannot assign requested address") || message.contains("ENOBUFS")
                    || message.contains("No buffer space"))) return true;
        }
        return false;
    }

    /**
     * Uploads take turns, in the line of this carrier and with the other carriers.
     * It returns the time until the next turn, a long time if nobody waits.
     */
    private long serve() {
        for (int served = 0; !line.isEmpty() && active() && !gate.exhausted(); ) {
            if (full()) return SECOND;
            if (served >= MAX_SERVED) return 0;
            long now = pace.now();
            if (paid <= 0) {
                if (turn == 0) turn = pace.reserve(now, UploadPace.TURN);
                if (turn > now) return turn - now;
                turn = 0;
                paid += UploadPace.TURN;
            }
            Stream s = line.remove();
            s.lined = false;
            if (s.queue == null || s.queue.isEmpty()) s.free = UploadPace.TURN; // It does not need its turn.
            int n = 0;
            try { n = s.write(UploadPace.TURN); }
            catch (IOException | RuntimeException failed) { s.fail(failed); }
            paid -= n;
            served += n;
            // A stream that its own socket holds up comes back once that has room.
            if (n > 0 && streams.get(s.id) == s) {
                s.lined = true;
                line.add(s);
                s.interests();
            }
        }
        if (line.isEmpty() && (turn != 0 || paid != 0)) {
            pace.book(pace.now(), -paid - (turn != 0 ? UploadPace.TURN : 0));
            turn = paid = 0;
        }
        return SECOND;
    }

    private void expire() {
        long now = System.nanoTime();
        nextSweep = now + SECOND;
        Iterator<Stream> it = streams.values().iterator();
        while (it.hasNext()) {
            Stream s = it.next();
            if (now - s.until < 0 && (!s.udp || s.socket.channel.isOpen())) continue;
            it.remove();
            if (s.connecting && active() && !gate.exhausted()) progress.fail(LocalProxy.Problem.CONNECT);
            else s.noReply();
            s.dispose();
            signal(RESET, s.id);
            if (full()) break;
        }
    }

    private final class UdpSocket {
        final UdpSource source;
        final UdpBind binder;
        final DatagramChannel channel;
        final SelectionKey key;
        final Map<SocketAddress, Stream> peers = new HashMap<>();
        final LinkedHashSet<Stream> writers = new LinkedHashSet<>();

        UdpSocket(UdpSource source, UdpBind binder) throws IOException {
            this.source = source;
            this.binder = binder;
            // An unconnected channel permits empty packets and explicit
            // destinations. The sender of every reply is checked below.
            channel = DatagramChannel.open();
            try {
                binder.bind(channel.socket());
                channel.configureBlocking(false);
                channel.bind(new InetSocketAddress(0));
                key = channel.register(selector, SelectionKey.OP_READ, this);
            } catch (IOException | RuntimeException failed) {
                channel.close();
                throw failed;
            }
        }

        void process() {
            // Rotate the blocked streams without traversing idle peers.
            for (int left = writers.size(); left > 0 && key.isValid() && key.isWritable() && !writers.isEmpty(); left--) {
                Iterator<Stream> it = writers.iterator();
                Stream s = it.next();
                it.remove();
                int waiting = s.queue.size();
                try { s.push(); }
                catch (IOException | RuntimeException failed) { s.fail(failed); }
                if (s.queue.size() == waiting && !s.lined) break; // The network takes no more.
            }
            if (!key.isValid() || !key.isReadable() || gate.exhausted() || !active()) return;
            scratch.clear();
            try {
                Stream s = peers.get(channel.receive(scratch));
                if (s == null || (source != null && !s.sent) || scratch.position() > UDP_SIZE) return;
                s.deliver();
            } catch (PortUnreachableException unreachable) {
                // An asynchronous error on an unconnected socket does not
                // identify a peer. Never reset its unrelated destinations.
                if (source == null) close();
            } catch (IOException failed) {
                // Retire affected streams in the normal bounded expiry sweep.
                close();
            }
        }

        void interests() {
            if (!key.isValid()) return;
            int ops = SelectionKey.OP_READ | (writers.isEmpty() ? 0 : SelectionKey.OP_WRITE);
            if (key.interestOps() != ops) key.interestOps(ops);
        }

        void remove(Stream s) {
            writers.remove(s);
            peers.remove(s.peer);
            if (peers.isEmpty()) close();
            else interests();
        }

        void close() {
            if (source != null) sources.remove(source, this);
            key.cancel();
            try { channel.close(); } catch (IOException ignored) {}
        }
    }

    private final class Stream {
        final int id;
        final boolean udp, dns;
        final long idle;
        long until = System.nanoTime() + 10 * SECOND;
        boolean connected, connecting, fin, wroteFin, readFin, replied, awaitingReply;
        long asked; // when the first data left
        final Object place; // Every DNS question is about another one, although one server gets them all.
        SocketChannel tcp;
        UdpSocket socket;
        boolean sent;
        SocketAddress peer;
        SelectionKey key;
        int receiveCredit = CREDIT, sendCredit = CREDIT;
        ArrayDeque<ByteBuffer> queue;
        ArrayDeque<Long> since;      // of the datagrams in the queue
        int held;                    // bytes in the queue
        int free = UploadPace.TURN;  // what it may send before it has to wait in the line
        boolean lined;
        int over;                    // see count
        CreditTuner.Flow flow;       // of a stream with uploads
        UploadPace.Upload upload;    // of a TCP stream that had to wait in the line

        Stream(int id, boolean udp, InetAddress target, int port) {
            this.id = id;
            this.udp = udp;
            dns = port == 53;
            place = udp ? this : target;
            idle = (udp ? dns ? 5 : 90 : 180) * SECOND;
        }

        void touch() {
            until = System.nanoTime() + idle;
            activity.run();
        }

        void ready() {
            if (!active() || gate.exhausted() || !gate.local(ip)) { end(RESET); return; }
            if (connecting) { MuxServer.this.connecting--; connecting = false; }
            connected = true;
            if (udp) progress.udp();
            else {
                gate.heard(place);
                progress.connect();
            }
            touch();
            signal(READY, id);
            interests();
        }

        void interests() {
            boolean writing = !lined && queue != null && !queue.isEmpty();
            if (udp) {
                if (writing) socket.writers.add(this);
                else socket.writers.remove(this);
                socket.interests();
                return;
            }
            int ops = !readFin && sendCredit > 0 ? SelectionKey.OP_READ : 0;
            if (writing) ops |= SelectionKey.OP_WRITE;
            if (key.interestOps() != ops) key.interestOps(ops);
        }

        // False if there is no room. TCP data must not get lost then. A datagram
        // may, and a full queue gives up its oldest one: that tells the sender to
        // slow down, and what still arrives is current.
        boolean add(ByteBuffer body) {
            int n = body.remaining();
            if (queue == null) queue = new ArrayDeque<>(2);
            if (udp && queue.size() >= MAX_WAITING_UDP) {
                dropOldest();
            }
            if (queued >= MAX_QUEUE || pending + n > MAX_PENDING || pace.stored.get() + n > MAX_STORED
                    || queue.size() >= MAX_WAITING_TCP) return udp;
            ByteBuffer last = udp ? null : queue.peekLast();
            if (last != null && last.capacity() - last.limit() >= n) {
                int start = last.position(), end = last.limit();
                last.limit(end + n).position(end);
                last.put(body).position(start);
            } else {
                boolean join = last != null && last.remaining() + n <= SMALL;
                ByteBuffer copy = ByteBuffer.allocate(join ? SMALL : n);
                if (join) copy.put(queue.removeLast());
                else queued++;
                copy.put(body).flip();
                queue.add(copy);
            }
            store(n);
            held += n;
            if (udp) {
                if (since == null) since = new ArrayDeque<>(2);
                since.add(pace.now());
            } else {
                receiveCredit -= n;
                if (large) {
                    int ask = tuner.arrive(System.nanoTime(), n, flow());
                    if (ask != 0) signal(ASK, ask);
                }
            }
            return true;
        }

        private CreditTuner.Flow flow() {
            if (flow == null) flow = new CreditTuner.Flow();
            return flow;
        }

        private void dropOldest() {
            int n = queue.remove().remaining();
            since.remove();
            queued--;
            store(-n);
            held -= n;
        }

        /** Sends the first part at once, so nothing small waits. The rest waits in the line. */
        void push() throws IOException {
            if (lined) return;
            if (free > 0) {
                int n = write(free);
                free -= n;
                pace.book(pace.now(), n);
            }
            if (free > 0 || streams.get(id) != this) return;
            lined = true;
            if (!udp && upload == null) upload = new UploadPace.Upload(tcp.socket());
            line.add(this);
            interests();
        }

        /** Returns credit for what left. In a large window several pieces share one frame. */
        private void credit() {
            int window = CREDIT;
            if (large) {
                count();
                // Streams at rest keep their credit, so leave some for the next one.
                window = Math.min(tuner.window(System.nanoTime(), flow()), CREDIT + (CreditTuner.SPARE - spent + over) / 4);
                if (pace.stored.get() > MAX_STORED / 2) window = Math.min(window, CREDIT);
            }
            int n = window - receiveCredit - held;
            if (n <= 0 || large && n < window / 4) return;
            receiveCredit += n;
            count();
            ByteBuffer credit = frame(WINDOW, id, 4);
            credit.putInt(n);
            MuxServer.this.send(credit);
        }

        /** Keeps the sum of what the streams may still send or have stored here beyond CREDIT. */
        private void count() {
            int now = Math.max(receiveCredit + held - CREDIT, 0);
            spent += now - over;
            over = now;
        }

        /** Sends about as much as that, and returns how much. */
        int write(int most) throws IOException {
            int total = 0;
            while (total < most && queue != null && !queue.isEmpty() && !full() && active() && !gate.exhausted()) {
                if (udp) while (queue.size() > 1 && pace.now() - since.element() > pace.age()) dropOldest();
                ByteBuffer b = queue.element();
                int before = b.remaining();
                if (udp && !gate.reservePacket(before)) { end(RESET); return total; }
                int quota = udp ? before : gate.reserve(before);
                if (!udp && quota <= 0) { end(RESET); return total; }
                int n = 0, end = b.limit();
                try {
                    if (!active()) return total;
                    b.limit(b.position() + quota);
                    n = udp ? socket.binder.send(socket.channel, b, peer) : tcp.write(b);
                } finally {
                    b.limit(end);
                    if (quota > n) gate.refundPacket(quota - n);
                }
                if (n == 0 && before != 0) break;
                if (udp && n != before) throw new IOException("Short datagram");
                if (udp) sent = true;
                if (!readFin && !replied && !awaitingReply) {
                    awaitingReply = true;
                    asked = System.nanoTime();
                    if (!udp || dns) gate.asked(place); // Other datagrams promise no answer.
                }
                if (n > 0) gate.bytes(ip, n, 0);
                touch();
                store(-n);
                held -= n;
                total += n;
                if (n > 0) pace.left(pace.now(), n, udp ? UploadPace.DATAGRAMS : upload);
                if (!udp) credit();
                if (b.hasRemaining()) break;
                queue.remove();
                if (udp) since.remove();
                queued--;
            }
            if (fin && !wroteFin && (queue == null || queue.isEmpty())) {
                tcp.shutdownOutput();
                wroteFin = true;
                if (readFin) { end(0); return total; }
            }
            interests();
            return total;
        }

        void read() throws IOException {
            scratch.clear();
            scratch.limit(Math.min(TCP_SIZE, sendCredit));
            int n = tcp.read(scratch);
            if (n < 0) {
                readFin = true;
                noReply();
                signal(FIN, id);
                if (wroteFin) end(0); else interests();
                return;
            }
            if (n > 0) deliver();
        }

        void deliver() {
            if (!active() || gate.exhausted()) return;
            int n = scratch.position();
            if (udp) {
                if (!gate.reservePacket(n)) { end(RESET); return; }
            } else {
                n = gate.reserve(n);
                if (n == 0) { end(RESET); return; }
                sendCredit -= n;
            }
            scratch.flip();
            scratch.limit(n);
            ByteBuffer data = frame(DATA, id, n);
            data.put(scratch);
            send(data);
            if (!replied) {
                progress.reply();
                if (awaitingReply) gate.answered(System.nanoTime() - asked);
                replied = true;
                awaitingReply = false;
            }
            touch();
            interests();
        }

        void end(int type) {
            if (streams.remove(id) == null) return;
            dispose();
            if (type != 0) signal(type, id);
        }

        void fail(Throwable error) {
            // BUSY is only a failed OPEN. Sending it after READY would make
            // the client retire every stream carried on this connection.
            if (connected) {
                noReply();
                end(RESET);
                return;
            }
            LocalProxy.Problem reason = error instanceof LocalProxy.DialFailure
                    ? ((LocalProxy.DialFailure) error).problem
                    : resourcePressure(error) ? LocalProxy.Problem.BUSY
                    : error instanceof java.net.UnknownHostException ? LocalProxy.Problem.DNS
                    : udp ? LocalProxy.Problem.DATAGRAM : LocalProxy.Problem.CONNECT;
            if (refused(error)) gate.heard(place);
            if (active() && !gate.exhausted()) progress.fail(reason);
            end(reason == LocalProxy.Problem.BUSY ? BUSY : RESET);
        }

        void noReply() {
            // Record one unanswered request when the origin closes or times
            // out. A client RESET, revoked grant or carrier close is not an
            // upstream failure. A server may still receive after its own FIN.
            if (awaitingReply && active() && !gate.exhausted())
                progress.fail(LocalProxy.Problem.NO_REPLY);
            awaitingReply = false;
        }

        void dispose() {
            if (connecting) MuxServer.this.connecting--;
            if (lined) line.remove(this);
            receiveCredit = held = 0;
            count();
            if (key != null) key.cancel();
            pace.forget(upload);
            if (tcp != null) try { tcp.close(); } catch (IOException ignored) {}
            if (socket != null) socket.remove(this);
            if (queue != null) {
                queued -= queue.size();
                for (ByteBuffer b : queue) store(-b.remaining());
            }
            permits.release();
        }
    }
}
