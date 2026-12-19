package ai.twolab.relay;

import java.io.Closeable;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.SocketAddress;
import java.nio.ByteBuffer;
import java.nio.channels.*;
import java.util.ArrayDeque;
import java.util.HashMap;
import java.util.Iterator;
import java.util.Map;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;

import static ai.twolab.relay.MuxProtocol.*;

/**
 * One owner thread and one selector per carrier. A stream holds only its
 * network-bound upstream channel and state. Buffers are shared or acquired
 * on demand, never preallocated per stream.
 */
final class MuxServer implements Closeable {
    interface Connector {
        // Return a network-bound nonblocking channel. TCP connect must already
        // be initiated. The Android implementation validates the NAT64 prefix.
        SocketChannel tcp(InetAddress address, int port) throws IOException;
        DatagramChannel udp(InetAddress address, int port) throws IOException;
    }

    private static final int MAX_PENDING = 4 * 1024 * 1024;
    private static final int MAX_QUEUE = 16384;
    private static final int MAX_CONNECTING = 2048;
    private static final int MAX_PER_STREAM = 256;
    private static final long SECOND = TimeUnit.SECONDS.toNanos(1);

    private final SocketChannel carrier;
    private final Selector selector;
    private final Connector connector;
    private final LocalProxy.Gate gate;
    private final String ip;
    private final Semaphore permits;
    private final LocalProxy.Progress progress;
    private final Runnable activity;
    private final Map<Integer, Stream> streams = new HashMap<>();
    private final ByteBuffer input = ByteBuffer.allocate(128 * 1024);
    private final ByteBuffer scratch = ByteBuffer.allocate(UDP_SIZE + 1);
    private final ArrayDeque<ByteBuffer> output = new ArrayDeque<>();
    private int lastID, pending, queued, connecting, outgoing;
    private long nextSweep = System.nanoTime() + SECOND;
    private long blockedAt;
    private volatile boolean closing;

    MuxServer(Socket socket, Connector connector, LocalProxy.Gate gate, String ip,
              Semaphore permits, LocalProxy.Progress progress, Runnable activity) throws IOException {
        this.carrier = socket.getChannel();
        if (carrier == null) throw new IOException("No carrier channel");
        this.connector = connector;
        this.gate = gate;
        this.ip = ip;
        this.permits = permits;
        this.progress = progress;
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

    private boolean active() { return !closing && carrier.isOpen() && gate.active(ip); }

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
                link.interestOps(SelectionKey.OP_READ | (output.isEmpty() ? 0 : SelectionKey.OP_WRITE));
                if (buffered) selector.selectNow();
                else selector.select(250);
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
                    Stream s = (Stream) key.attachment();
                    try {
                        if (key.isConnectable() && s.tcp().finishConnect()) s.ready();
                        if (key.isValid() && key.isWritable()) s.write();
                        if (key.isValid() && key.isReadable() && !gate.exhausted()) s.read();
                    } catch (IOException | RuntimeException failed) {
                        s.fail(failed);
                    }
                }
            }
        } finally {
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
            if (type == OPEN_TCP || type == OPEN_UDP) {
                if (id <= lastID) throw new IOException("Reused stream ID");
                lastID = id;
                open(type, id, body);
                continue;
            }
            Stream s = streams.get(id);
            if (s == null) {
                if (id > lastID) throw new IOException("Unknown stream ID");
                continue; // A reset can race data and acknowledgments in flight.
            }
            if (type == RESET) { s.end(0); continue; }
            if (!s.connected) throw new IOException("Stream not ready");
            if (type == WINDOW) {
                int n = body.getInt();
                if (s.udp || n <= 0 || n > CREDIT - s.sendCredit)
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
                s.write();
            } catch (IOException | RuntimeException failed) {
                s.fail(failed);
            }
        }
        input.compact();
        return false;
    }

    private void open(int type, int id, ByteBuffer b) throws IOException {
        byte[] raw = new byte[b.remaining() - 2];
        b.get(raw);
        int port = b.getShort() & 65535;
        if (port == 0) throw new IOException("Invalid port");
        InetAddress ipTarget = InetAddress.getByAddress(raw);
        // The connector checks the selected network's NAT64 prefix. Reject
        // nonpublic IPv4 and local/multicast v6 here before calling it.
        if ((ipTarget.getAddress().length == 4 && !NetworkPolicy.publicIP(ipTarget)) ||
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
        boolean udp = type == OPEN_UDP;
        Stream s = new Stream(id, udp, port);
        streams.put(id, s);
        try {
            s.channel = udp ? connector.udp(ipTarget, port) : connector.tcp(ipTarget, port);
            if (!active() || gate.exhausted() || !gate.local(ip)) { s.end(RESET); return; }
            if (udp) {
                // Connected writes can elide empty datagrams. Pin both
                // directions explicitly so zero bytes remain a real message.
                DatagramChannel d = (DatagramChannel) s.channel;
                s.peer = d.getRemoteAddress();
                if (s.peer != null) d.disconnect();
                else s.peer = new InetSocketAddress(ipTarget, port);
            }
            s.key = s.channel.register(selector, 0, s);
            if (udp || s.tcp().isConnected()) s.ready();
            else {
                connecting++;
                s.connecting = true;
                s.key.interestOps(SelectionKey.OP_CONNECT);
            }
        } catch (IOException | RuntimeException failed) {
            s.fail(failed);
        }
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

    private void expire() {
        long now = System.nanoTime();
        nextSweep = now + SECOND;
        Iterator<Stream> it = streams.values().iterator();
        while (it.hasNext()) {
            Stream s = it.next();
            if (now - s.until < 0) continue;
            it.remove();
            if (s.connecting && active() && !gate.exhausted()) progress.fail(LocalProxy.Problem.CONNECT);
            else s.noReply();
            s.dispose();
            signal(RESET, s.id);
            if (full()) break;
        }
    }

    private final class Stream {
        final int id;
        final boolean udp;
        final long idle;
        long until = System.nanoTime() + 10 * SECOND;
        boolean connected, connecting, fin, wroteFin, readFin, replied, awaitingReply;
        SelectableChannel channel;
        SocketAddress peer;
        SelectionKey key;
        int receiveCredit = CREDIT, sendCredit = CREDIT;
        ArrayDeque<ByteBuffer> queue;

        Stream(int id, boolean udp, int port) {
            this.id = id;
            this.udp = udp;
            idle = (udp ? port == 53 ? 5 : 90 : 180) * SECOND;
        }

        SocketChannel tcp() { return (SocketChannel) channel; }

        void touch() {
            until = System.nanoTime() + idle;
            activity.run();
        }

        void ready() {
            if (!active() || gate.exhausted() || !gate.local(ip)) { end(RESET); return; }
            if (connecting) { MuxServer.this.connecting--; connecting = false; }
            connected = true;
            if (udp) progress.udp(); else progress.connect();
            touch();
            signal(READY, id);
            interests();
        }

        void interests() {
            int ops = (!readFin && (udp || sendCredit > 0)) ? SelectionKey.OP_READ : 0;
            if (queue != null && !queue.isEmpty()) ops |= SelectionKey.OP_WRITE;
            if (key.interestOps() != ops) key.interestOps(ops);
        }

        boolean add(ByteBuffer body) {
            int n = body.remaining();
            if (queued >= MAX_QUEUE || pending + n > MAX_PENDING) return false;
            if (queue == null) queue = new ArrayDeque<>(2);
            if (queue.size() >= MAX_PER_STREAM) return false;
            ByteBuffer copy = ByteBuffer.allocate(n);
            copy.put(body);
            copy.flip();
            queue.add(copy);
            queued++;
            pending += n;
            if (!udp) receiveCredit -= n;
            return true;
        }

        void write() throws IOException {
            while (queue != null && !queue.isEmpty() && !full() && active() && !gate.exhausted()) {
                ByteBuffer b = queue.element();
                int before = b.remaining();
                if (udp && !gate.reservePacket(before)) { end(RESET); return; }
                int quota = udp ? before : gate.reserve(before);
                if (!udp && quota <= 0) { end(RESET); return; }
                int n = 0;
                try {
                    if (!active()) return;
                    b.limit(b.position() + quota);
                    n = udp ? ((DatagramChannel) channel).send(b, peer) : tcp().write(b);
                } finally {
                    b.limit(b.capacity());
                    if (quota > n) gate.refundPacket(quota - n);
                }
                if (n == 0 && before != 0) break;
                if (udp && n != before) throw new IOException("Short datagram");
                if (!readFin && !replied) awaitingReply = true;
                if (n > 0) gate.bytes(ip, n, 0);
                touch();
                pending -= n;
                if (!udp) {
                    receiveCredit += n;
                    ByteBuffer credit = frame(WINDOW, id, 4);
                    credit.putInt(n);
                    send(credit);
                }
                if (b.hasRemaining()) break;
                queue.remove();
                queued--;
            }
            if (fin && !wroteFin && (queue == null || queue.isEmpty())) {
                tcp().shutdownOutput();
                wroteFin = true;
                if (readFin) { end(0); return; }
            }
            interests();
        }

        void read() throws IOException {
            scratch.clear();
            if (udp) {
                if (!peer.equals(((DatagramChannel) channel).receive(scratch))) return;
                if (scratch.position() > UDP_SIZE) return;
            } else {
                scratch.limit(Math.min(TCP_SIZE, sendCredit));
                int n = tcp().read(scratch);
                if (n < 0) {
                    readFin = true;
                    noReply();
                    signal(FIN, id);
                    if (wroteFin) end(0); else interests();
                    return;
                }
                if (n == 0) return;
            }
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
            if (!replied) { progress.reply(); replied = true; awaitingReply = false; }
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
            if (key != null) key.cancel();
            if (channel != null) try { channel.close(); } catch (IOException ignored) {}
            if (queue != null) {
                queued -= queue.size();
                for (ByteBuffer b : queue) pending -= b.remaining();
            }
            permits.release();
        }
    }
}
