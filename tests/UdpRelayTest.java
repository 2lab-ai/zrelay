package ai.twolab.relay;

import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.net.*;
import java.util.Arrays;
import java.util.concurrent.atomic.AtomicInteger;

/** Real UDP and framed TCP on loopback. The dialer substitutes a local peer for a public destination. */
public final class UdpRelayTest {
    private static final class Gate implements LocalProxy.Gate {
        volatile boolean approved;
        volatile int remaining = Integer.MAX_VALUE;
        final AtomicInteger up = new AtomicInteger(), down = new AtomicInteger();
        public boolean local(String ip) { return true; }
        public LocalProxy.State status(String ip, boolean register) {
            return approved ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
        }
        public boolean allowed(String ip) { return approved; }
        public boolean full(String ip) { return active(ip); }
        public boolean exhausted() { return remaining == 0; }
        public synchronized boolean reservePacket(int n) {
            if (remaining < n) return false;
            remaining -= n;
            return true;
        }
        public void bytes(String ip, long sent, long received) {
            up.addAndGet((int)sent);
            down.addAndGet((int)received);
        }
    }

    private static Socket open(LocalProxy relay, String target, int code) throws IOException {
        return open(relay, target, code, new byte[0]);
    }

    private static Socket open(LocalProxy relay, String target, int code, byte[] early) throws IOException {
        Socket s = new Socket("127.0.0.1", relay.port());
        s.setSoTimeout(3000);
        ByteArrayOutputStream request = new ByteArrayOutputStream();
        new DataOutputStream(request).writeBytes(
                "ZUDP " + target + " HTTP/1.1\r\nHost: " + target + "\r\n\r\n");
        request.write(early);
        request.writeTo(s.getOutputStream());
        StringBuilder header = new StringBuilder();
        while (!header.toString().endsWith("\r\n\r\n")) {
            int b = s.getInputStream().read();
            if (b < 0 || header.length() > 4096) throw new IOException("Bad response " + header);
            header.append((char)b);
        }
        assert header.toString().startsWith("HTTP/1.1 " + code + " ") : header;
        if (code == 200) {
            assert header.toString().equals("HTTP/1.1 200 Connection Established\r\n"
                    + "X-ZRelay-Capacity: 16\r\n\r\n") : header;
        } else {
            assert header.indexOf("X-ZRelay-Capacity:") < 0 : header;
        }
        return s;
    }

    private static void send(Socket c, byte[] data) throws IOException {
        DataOutputStream out = new DataOutputStream(c.getOutputStream());
        out.writeShort(data.length);
        out.write(data);
    }

    private static void read(Socket c, byte[] expected) throws IOException {
        DataInputStream in = new DataInputStream(c.getInputStream());
        byte[] data = new byte[in.readUnsignedShort()];
        in.readFully(data);
        assert Arrays.equals(data, expected);
    }

    private static SocketAddress receive(DatagramSocket server, byte[] expected) throws IOException {
        DatagramPacket p = new DatagramPacket(new byte[65535], 65535);
        server.receive(p);
        assert Arrays.equals(Arrays.copyOf(p.getData(), p.getLength()), expected);
        return p.getSocketAddress();
    }

    private static void reply(DatagramSocket server, SocketAddress peer, byte[] bytes) throws IOException {
        server.send(new DatagramPacket(bytes, bytes.length, peer));
    }

    private static void failedSendRestoresQuota(Inet4Address bind) throws IOException {
        Gate gate = new Gate();
        gate.approved = true;
        SessionMeter meter = new SessionMeter(gate, 1);
        AtomicInteger attempted = new AtomicInteger();
        try (DatagramSocket socket = new DatagramSocket(0, bind) {
                 @Override public void send(DatagramPacket packet) throws IOException {
                     attempted.set(packet.getLength());
                     throw new SocketException("Network unavailable");
                 }
             };
             LocalProxy relay = new LocalProxy(bind, 0, meter, (h,p) -> { throw new AssertionError("TCP"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true,
                     (host,port) -> new LocalProxy.UdpEndpoint(socket, new InetSocketAddress(bind, port)), null);
             Socket c = open(relay, "peer.invalid:53", 200)) {
            send(c, new byte[200]);
            assert c.getInputStream().read() == -1;
            assert attempted.get() == 200 && meter.total() == 0;
            assert meter.remaining() == 1_000_000 : "Unsent datagram charged to quota: " + meter.remaining();
        }
    }

    private static void framedReads(Inet4Address bind) throws IOException {
        Gate gate = new Gate();
        gate.approved = true;
        // A complete frame and the first length byte of an 8192-byte frame
        // arrive with the request. Hold back the second byte until the reply.
        try (DatagramSocket server = new DatagramSocket(0, bind);
             LocalProxy relay = new LocalProxy(bind, 0, gate, (h,p) -> { throw new AssertionError("TCP"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true, (host,port) ->
                     new LocalProxy.UdpEndpoint(new DatagramSocket(0, bind),
                             (InetSocketAddress)server.getLocalSocketAddress()), null);
             Socket c = open(relay, "peer.invalid:53", 200, new byte[]{0, 1, 42, 32})) {
            server.setSoTimeout(3000);
            SocketAddress peer = receive(server, new byte[]{42});
            ByteArrayOutputStream batch = new ByteArrayOutputStream();
            DataOutputStream out = new DataOutputStream(batch);
            int total = 1;
            byte[][] frames = {new byte[8192], {}, new byte[8193], new byte[65507], {5, 6}};
            for (int i = 0; i < frames.length; ++i) {
                byte[] frame = frames[i];
                for (int j = 0; j < frame.length; ++j) frame[j] = (byte)(j * 31 + i);
                if (i == 0) out.writeByte(0); else out.writeShort(frame.length);
                out.write(frame);
                total += frame.length;
            }
            batch.writeTo(c.getOutputStream());
            for (byte[] frame : frames) assert peer.equals(receive(server, frame));
            // EOF inside the next frame must never reuse stale payload or spend quota.
            c.getOutputStream().write(new byte[]{0, 3, 9});
            c.shutdownOutput();
            assert c.getInputStream().read() == -1;
            assert gate.up.get() == total && gate.remaining == Integer.MAX_VALUE - total;
        }
    }

    public static void main(String[] args) throws Exception {
        Inet4Address bind = (Inet4Address) InetAddress.getByName("127.0.0.1");
        failedSendRestoresQuota(bind);
        framedReads(bind);
        Gate gate = new Gate();
        AtomicInteger dials = new AtomicInteger();
        try (DatagramSocket server = new DatagramSocket(0, bind);
             DatagramSocket other = new DatagramSocket(0, bind);
             LocalProxy relay = new LocalProxy(bind, 0, gate, (h,p) -> { throw new AssertionError("TCP"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true, (host,port) -> {
                         assert host.equals("peer.invalid") && (port == 1 || port == 65535);
                         dials.incrementAndGet();
                         return new LocalProxy.UdpEndpoint(new DatagramSocket(0, bind),
                                 (InetSocketAddress)server.getLocalSocketAddress());
                     }, null)) {
            server.setSoTimeout(3000);
            open(relay, "peer.invalid:1", 403).close();
            gate.approved = true;
            open(relay, "peer.invalid:0", 400).close();
            open(relay, "peer.invalid:65536", 400).close();
            assert dials.get() == 0;
            byte[] empty = {}, full = new byte[65507], one = {5};
            full[65506] = 8;
            try (Socket a = open(relay, "peer.invalid:1", 200);
                 Socket b = open(relay, "peer.invalid:65535", 200)) {
                send(a, empty);
                SocketAddress first = receive(server, empty);
                send(b, full);
                SocketAddress second = receive(server, full);
                assert !first.equals(second);
                reply(other, first, new byte[]{99}); // wrong source port, same IP
                reply(server, first, empty);
                reply(server, first, full);
                reply(server, second, one);
                read(a, empty);
                read(a, full);
                read(b, one);
                send(a, one);
                assert first.equals(receive(server, one));
                gate.approved = false;
                relay.disconnect("127.0.0.1");
                assert a.getInputStream().read() == -1 && b.getInputStream().read() == -1;
            }
            assert gate.up.get() == 65508 && gate.down.get() == 65508;
            gate.approved = true;
            gate.remaining = 2;
            try (Socket c = open(relay, "peer.invalid:1", 200)) {
                send(c, new byte[3]);
                assert c.getInputStream().read() == -1;
                assert gate.remaining == 2;
            }
            try (Socket c = open(relay, "peer.invalid:1", 200)) {
                new DataOutputStream(c.getOutputStream()).writeShort(65508);
                assert c.getInputStream().read() == -1;
            }
            try (Socket c = open(relay, "peer.invalid:1", 200)) {
                send(c, one);
                reply(server, receive(server, one), new byte[2]);
                assert c.getInputStream().read() == -1;
                assert gate.remaining == 1;
            }
            assert gate.up.get() == 65509 && gate.down.get() == 65508;
        }
        System.out.println("UDP PASS: port limits, isolated peers, empty/full packets, source, revocation, quota");
    }
}
