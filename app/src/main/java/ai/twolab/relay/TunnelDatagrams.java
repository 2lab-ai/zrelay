package ai.twolab.relay;

import java.io.Closeable;
import java.io.IOException;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.ByteBuffer;
import java.nio.channels.DatagramChannel;
import java.nio.channels.SelectionKey;
import java.nio.channels.Selector;
import java.security.SecureRandom;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Iterator;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.Semaphore;
import java.util.concurrent.SynchronousQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;

/** Optional full-tunnel datagram transport. Only the selector thread owns UDP flow maps. */
final class TunnelDatagrams implements LocalProxy.Datagrams {
    interface Uplink {
        // The connected socket pins replies to the vetted destination on the chosen network.
        DatagramChannel open(InetAddress target, int port) throws IOException;
        byte[] echo(Inet4Address target, byte[] packet) throws IOException;
    }

    // Network byte order: cookie[16], protocol, address size, flow id[4], port[2], IP, payload.
    private static final int FIXED = 24, UDP = 17, ICMP = 1, MAX_DATA = 1450;
    private static final int MAX_PACKET = FIXED + 16 + MAX_DATA;
    private static final int PER_CLIENT = 64, MAX_FLOWS = 192, BATCH = 32;
    private static final long SWEEP_NS = TimeUnit.SECONDS.toNanos(1);
    private final ConcurrentHashMap<String, Peer> peers = new ConcurrentHashMap<>();
    private final Set<Flow> active = new HashSet<>();
    private final SecureRandom random = new SecureRandom();
    private final LocalProxy.Gate gate;
    private final Uplink uplink;
    private final Selector selector;
    private final DatagramChannel local;
    private final Thread worker;
    private final ThreadPoolExecutor echoes = new ThreadPoolExecutor(0, 4, 15, TimeUnit.SECONDS,
            new SynchronousQueue<>(), task -> thread(task, "zRelay-echo"));
    private volatile boolean stopped, sweepNow;

    private static Thread thread(Runnable task, String name) {
        Thread result = new Thread(null, task, name, 256 * 1024L);
        result.setDaemon(true);
        return result;
    }

    private static final class Peer {
        final String ip;
        final byte[] token = new byte[16];
        final String hex;
        final Map<Integer, Flow> flows = new HashMap<>();
        final Semaphore echoSlots = new Semaphore(2);
        final Set<Thread> inFlight = new HashSet<>();

        Peer(String ip, SecureRandom random) {
            this.ip = ip;
            random.nextBytes(token);
            String digits = "0123456789abcdef";
            StringBuilder text = new StringBuilder(32);
            for (byte b : token) text.append(digits.charAt((b & 255) >>> 4)).append(digits.charAt(b & 15));
            hex = text.toString();
        }

        boolean matches(ByteBuffer packet) {
            int difference = 0;
            for (int i = 0; i < token.length; i++) difference |= token[i] ^ packet.get(i);
            return difference == 0;
        }
    }

    private static final class Flow {
        final Peer peer;
        final InetSocketAddress client;
        final DatagramChannel channel;
        final int id;
        final byte[] header;
        final long timeout;
        long last = System.nanoTime();

        Flow(Peer peer, InetSocketAddress client, DatagramChannel channel, int id, int port, ByteBuffer packet) {
            this.peer = peer;
            this.client = client;
            this.channel = channel;
            this.id = id;
            timeout = TimeUnit.SECONDS.toNanos(port == 53 ? 5 : 60);
            header = new byte[FIXED + packet.get(17)];
            packet.get(header);
        }

        boolean matches(InetSocketAddress from, ByteBuffer packet) {
            if (!client.equals(from) || header.length != FIXED + packet.get(17)) return false;
            // IP, port, protocol and flow ID are immutable for the life of this connected socket.
            for (int i = 16; i < header.length; i++) if (packet.get(i) != header[i]) return false;
            return true;
        }
    }

    TunnelDatagrams(Inet4Address bind, int port, LocalProxy.Gate gate, Uplink uplink) throws IOException {
        if (bind == null || !(bind.isSiteLocalAddress() || bind.isLoopbackAddress())
                || gate == null || uplink == null) throw new IllegalArgumentException("Private interface required");
        this.gate = gate;
        this.uplink = uplink;
        selector = Selector.open();
        DatagramChannel channel = null;
        try {
            local = channel = DatagramChannel.open();
            local.configureBlocking(false);
            local.socket().bind(new InetSocketAddress(bind, port));
            local.register(selector, SelectionKey.OP_READ);
            worker = thread(this::loop, "zRelay-datagrams");
            worker.start();
        } catch (IOException | RuntimeException ex) {
            closeQuietly(channel);
            closeQuietly(selector);
            throw ex;
        }
    }

    int port() { return local.socket().getLocalPort(); }

    private boolean approved(String ip) {
        return !stopped && !gate.exhausted() && gate.local(ip)
                && gate.status(ip, false) == LocalProxy.State.APPROVED;
    }

    private boolean current(Peer peer) {
        return peers.get(peer.ip) == peer && approved(peer.ip);
    }

    @Override public synchronized String token(String ip) {
        if (ip == null || !approved(ip)) return null;
        return peers.computeIfAbsent(ip, key -> new Peer(key, random)).hex;
    }

    @Override public synchronized void disconnect(String ip) {
        Peer peer = ip == null ? null : peers.remove(ip);
        if (peer != null) {
            for (Thread task : peer.inFlight) task.interrupt();
            sweepNow = true;
            selector.wakeup();
        }
    }

    private synchronized void stop() {
        if (stopped) return;
        stopped = true;
        peers.clear();
        closeQuietly(local);
        selector.wakeup();
        echoes.shutdownNow();
    }

    @Override public void close() {
        stop();
        if (Thread.currentThread() != worker) {
            try { worker.join(500); }
            catch (InterruptedException ex) { Thread.currentThread().interrupt(); }
        }
    }

    private static void closeQuietly(Closeable value) {
        if (value != null) try { value.close(); } catch (IOException ignored) { }
    }

    private void drop(Flow flow) {
        active.remove(flow);
        flow.peer.flows.remove(flow.id);
        closeQuietly(flow.channel);
    }

    private void sweep(long now) {
        sweepNow = false;
        for (Iterator<Flow> it = active.iterator(); it.hasNext();) {
            Flow flow = it.next();
            if (now - flow.last >= flow.timeout || !current(flow.peer) || !flow.channel.isOpen()) {
                it.remove();
                flow.peer.flows.remove(flow.id);
                closeQuietly(flow.channel);
            }
        }
    }

    private void loop() {
        // One reusable buffer, plus a sentinel byte to reject oversized responses without truncation.
        ByteBuffer buffer = ByteBuffer.allocateDirect(MAX_PACKET + 1);
        long lastSweep = System.nanoTime();
        try {
            while (!stopped) {
                selector.select(1000);
                long now = System.nanoTime();
                if (sweepNow || now - lastSweep >= SWEEP_NS) {
                    sweep(now);
                    lastSweep = now;
                }
                Iterator<SelectionKey> keys = selector.selectedKeys().iterator();
                while (!stopped && keys.hasNext()) {
                    SelectionKey key = keys.next();
                    keys.remove();
                    if (!key.isValid()) continue;
                    Flow flow = (Flow)key.attachment();
                    try {
                        for (int i = 0; !stopped && i < BATCH; i++) {
                            buffer.clear();
                            if (flow == null) {
                                InetSocketAddress client = (InetSocketAddress)local.receive(buffer);
                                if (client == null) break;
                                buffer.flip();
                                request(client, buffer);
                            } else if (!reply(flow, buffer)) break;
                        }
                    } catch (IOException | RuntimeException failure) {
                        // A failed UDP destination must not tear down other clients.
                        if (flow != null) drop(flow);
                        else if (!local.isOpen()) return;
                    }
                }
            }
        } catch (IOException closed) {
            // Shut the session down if the selector itself becomes unavailable.
        } finally {
            stop();
            for (Flow flow : active) closeQuietly(flow.channel);
            active.clear();
            closeQuietly(selector);
        }
    }

    private void request(InetSocketAddress client, ByteBuffer packet) throws IOException {
        int size = packet.remaining();
        if (size < FIXED + 4 || size > MAX_PACKET || !(client.getAddress() instanceof Inet4Address)) return;
        Peer peer = peers.get(client.getAddress().getHostAddress());
        if (peer == null || !peer.matches(packet) || !gate.local(peer.ip, client.getPort())) return;
        int protocol = packet.get(16) & 255, length = packet.get(17) & 255;
        int id = packet.getInt(18), port = packet.getShort(22) & 65535;
        if ((length != 4 && length != 16) || size < FIXED + length || size > FIXED + length + MAX_DATA) return;
        if (protocol == UDP) {
            if (port == 0) return;
            Flow flow = peer.flows.get(id);
            if (flow != null && System.nanoTime() - flow.last >= flow.timeout) {
                drop(flow);
                flow = null;
            }
            if (flow == null) {
                if (peer.flows.size() >= PER_CLIENT || active.size() >= MAX_FLOWS || !current(peer)) return;
                InetAddress address = target(packet, length);
                if (address == null) return;
                DatagramChannel channel = uplink.open(address, port);
                if (channel == null) return;
                try {
                    if (!channel.isConnected() || !current(peer)) return;
                    channel.configureBlocking(false);
                    flow = new Flow(peer, client, channel, id, port, packet);
                    channel.register(selector, SelectionKey.OP_READ, flow);
                    active.add(flow);
                    peer.flows.put(id, flow);
                    channel = null;
                } finally {
                    closeQuietly(channel);
                }
            } else {
                if (!flow.matches(client, packet)) return;
                packet.position(flow.header.length);
            }
            try {
                synchronized (this) {
                    int n = packet.remaining();
                    if (!current(peer) || !gate.reservePacket(n)) return;
                    if (flow.channel.write(packet) == n) {
                        flow.last = System.nanoTime();
                        gate.bytes(peer.ip, n, 0);
                    }
                }
            } catch (IOException | RuntimeException failed) {
                drop(flow);
            }
        } else if (protocol == ICMP && length == 4 && port == 0 && size >= FIXED + 4 + 8 && current(peer)) {
            InetAddress address = target(packet, length);
            if (address != null) echo(peer, client, (Inet4Address)address, packet);
        }
    }

    private static InetAddress target(ByteBuffer packet, int length) throws IOException {
        byte[] raw = new byte[length];
        packet.position(FIXED);
        packet.get(raw);
        packet.rewind();
        InetAddress address = InetAddress.getByAddress(raw);
        // Reject IPv4-mapped IPv6 encodings rather than accepting ambiguous header lengths.
        return address.getAddress().length == length && NetworkPolicy.publicIP(address) ? address : null;
    }

    private boolean reply(Flow flow, ByteBuffer buffer) throws IOException {
        buffer.position(flow.header.length);
        if (flow.channel.receive(buffer) == null) return false;
        int end = buffer.position();
        if (end > flow.header.length + MAX_DATA || System.nanoTime() - flow.last >= flow.timeout) return false;
        buffer.position(0);
        buffer.put(flow.header);
        buffer.position(0);
        buffer.limit(end);
        if (send(flow.peer, flow.client, buffer, end - flow.header.length)) flow.last = System.nanoTime();
        return true;
    }

    private synchronized boolean send(Peer peer, InetSocketAddress client, ByteBuffer frame, int n)
            throws IOException {
        if (!current(peer) || !gate.reservePacket(n)) return false;
        if (local.send(frame, client) == 0) return false;
        gate.bytes(peer.ip, 0, n);
        return true;
    }

    private void echo(Peer peer, InetSocketAddress client, Inet4Address address, ByteBuffer packet) {
        final int offset = FIXED + 4;
        if (packet.get(offset) != 8 || packet.get(offset + 1) != 0 || !peer.echoSlots.tryAcquire()) return;
        byte[] frame = new byte[packet.remaining()];
        packet.get(frame);
        byte[] body = new byte[frame.length - offset];
        System.arraycopy(frame, offset, body, 0, body.length);
        if (checksum(body) != 0) {
            peer.echoSlots.release();
            return;
        }
        try {
            echoes.execute(() -> {
                try {
                    synchronized (this) {
                        if (!current(peer) || !gate.reservePacket(body.length)) return;
                        peer.inFlight.add(Thread.currentThread());
                        gate.bytes(peer.ip, body.length, 0);
                    }
                    byte[] result = uplink.echo(address, body);
                    if (result == null || result.length != body.length || result[0] != 0 || result[1] != 0
                            || checksum(result) != 0) return;
                    // Match the original identifier, sequence and every payload byte.
                    for (int i = 4; i < result.length; i++) if (frame[offset + i] != result[i]) return;
                    System.arraycopy(result, 0, frame, offset, result.length);
                    send(peer, client, ByteBuffer.wrap(frame), result.length);
                } catch (IOException | RuntimeException ignored) {
                    // A timeout or unavailable ICMP socket must not synthesize a reply.
                } finally {
                    synchronized (this) { peer.inFlight.remove(Thread.currentThread()); }
                    peer.echoSlots.release();
                }
            });
        } catch (RejectedExecutionException busy) {
            peer.echoSlots.release();
        }
    }

    static int checksum(byte[] body) {
        int sum = 0;
        for (int i = 0; i < body.length; i += 2) {
            sum += (body[i] & 255) << 8;
            if (i + 1 < body.length) sum += body[i + 1] & 255;
            sum = (sum & 65535) + (sum >>> 16);
        }
        return (~sum) & 65535;
    }
}
