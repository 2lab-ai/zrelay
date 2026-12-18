package ai.twolab.relay;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.Socket;
import java.net.SocketTimeoutException;
import java.nio.ByteBuffer;
import java.nio.channels.DatagramChannel;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

/** Public target addresses are protocol fixtures. The fake uplink connects only to loopback. */
public final class TunnelDatagramsTest {
    static final String IP = "127.0.0.1";
    static final byte[] DATA = {11, -1, 42, 0, 9};

    static final class Gate implements LocalProxy.Gate {
        volatile LocalProxy.State state = LocalProxy.State.PENDING;
        volatile int remaining = 1000000;
        volatile int tx, rx;
        public boolean local(String ip) { return IP.equals(ip) || "127.0.0.2".equals(ip); }
        public LocalProxy.State status(String ip, boolean register) {
            if (register) throw new AssertionError("must not authorize by UDP");
            return state;
        }
        public boolean allowed(String ip) { throw new AssertionError("must not register or refresh"); }
        public synchronized void bytes(String ip, long up, long down) { tx += up; rx += down; }
        public synchronized boolean reservePacket(int size) {
            if (remaining < size) return false;
            remaining -= size;
            return true;
        }
        public boolean exhausted() { return remaining == 0; }
    }

    static final class Uplink implements TunnelDatagrams.Uplink {
        final DatagramSocket sink;
        final AtomicInteger opens = new AtomicInteger(), echoes = new AtomicInteger();
        final CountDownLatch entered = new CountDownLatch(1), release = new CountDownLatch(1);
        volatile DatagramChannel latest;
        volatile int mode;

        Uplink(DatagramSocket sink) { this.sink = sink; }
        public DatagramChannel open(InetAddress address, int port) throws IOException {
            opens.incrementAndGet();
            if (!NetworkPolicy.publicIP(address) || port <= 0) throw new AssertionError();
            DatagramChannel channel = DatagramChannel.open();
            channel.connect(sink.getLocalSocketAddress());
            return latest = channel;
        }
        public byte[] echo(Inet4Address address, byte[] request) throws IOException {
            echoes.incrementAndGet();
            if (!"8.8.8.8".equals(address.getHostAddress())) throw new AssertionError();
            if (mode == 1) return null;
            if (mode == 2) request[5] ^= 1;
            if (mode == 3) {
                entered.countDown();
                try { release.await(1500, TimeUnit.MILLISECONDS); }
                catch (InterruptedException interrupted) { throw new IOException(interrupted); }
            }
            return echoBody(request, false);
        }
    }

    private static byte[] echoBody(byte[] body, boolean request) {
        byte[] copy = body.clone();
        copy[0] = request ? (byte)8 : 0;
        copy[2] = copy[3] = 0;
        int sum = TunnelDatagrams.checksum(copy);
        copy[2] = (byte)(sum >>> 8);
        copy[3] = (byte)sum;
        return copy;
    }

    private static byte[] frame(String token, int protocol, String target, int port, int id, byte[] data)
            throws IOException {
        byte[] ip = InetAddress.getByName(target).getAddress();
        ByteBuffer packet = ByteBuffer.allocate(24 + ip.length + data.length);
        for (int i = 0; i < 32; i += 2) packet.put((byte)Integer.parseInt(token.substring(i, i + 2), 16));
        packet.put((byte)protocol).put((byte)ip.length).putInt(id).putShort((short)port).put(ip).put(data);
        return packet.array();
    }

    private static void send(DatagramSocket socket, TunnelDatagrams server, byte[] data) throws IOException {
        socket.send(new DatagramPacket(data, data.length, InetAddress.getByName(IP), server.port()));
    }

    private static DatagramPacket receive(DatagramSocket socket, byte[] expected) throws IOException {
        DatagramPacket packet = new DatagramPacket(new byte[65535], 65535);
        socket.setSoTimeout(2500);
        socket.receive(packet);
        assert Arrays.equals(Arrays.copyOf(packet.getData(), packet.getLength()), expected);
        return packet;
    }

    private static void silent(DatagramSocket socket) throws IOException {
        socket.setSoTimeout(110);
        try {
            socket.receive(new DatagramPacket(new byte[1], 1));
            throw new AssertionError("Unexpected datagram");
        } catch (SocketTimeoutException expected) { }
    }

    private static String handshake(int port) throws IOException {
        try (Socket tcp = new Socket(IP, port)) {
            tcp.setSoTimeout(2500);
            String header = "GET /tunnel HTTP/1.1\r\nHost: " + IP + ":" + port + "\r\n\r\n";
            tcp.getOutputStream().write(header.getBytes(StandardCharsets.US_ASCII));
            InputStream in = tcp.getInputStream();
            ByteArrayOutputStream response = new ByteArrayOutputStream();
            byte[] data = new byte[2048];
            for (int n; (n = in.read(data)) >= 0;) response.write(data, 0, n);
            return response.toString("US-ASCII");
        }
    }

    public static void main(String[] args) throws Exception {
        Inet4Address local = (Inet4Address)InetAddress.getByName(IP);
        Gate gate = new Gate();
        try (DatagramSocket laptop = new DatagramSocket(0, local);
             DatagramSocket other = new DatagramSocket(0, local);
             DatagramSocket sink = new DatagramSocket(0, local)) {
            Uplink link = new Uplink(sink);
            TunnelDatagrams server = new TunnelDatagrams(local, 0, gate, link);
            try (TunnelDatagrams relay = server;
                 LocalProxy http = new LocalProxy(local, server.port(), gate,
                         (host, port) -> { throw new AssertionError("unexpected upstream TCP"); },
                         false, true, false, LocalProxy.MIN_SESSIONS, null, ConnectDownloads.NONE, true)) {
                http.setTunnelDatagrams(relay);
                assert relay.token(IP) == null;
                assert handshake(http.port()).startsWith("HTTP/1.1 403 ");
                gate.state = LocalProxy.State.APPROVED;
                String token = relay.token(IP);
                assert token.matches("[0-9a-f]{32}") && token.equals(relay.token(IP));
                assert handshake(http.port()).endsWith("\r\n\r\nZR1 " + token);
                assert relay.token("192.168.1.100") == null;
                String wrong = relay.token("127.0.0.2");
                assert !wrong.equals(token);
                byte[] packet = frame(token, 17, "8.8.8.8", 53, 12, DATA);
                send(laptop, relay, frame(wrong, 17, "8.8.8.8", 53, 12, DATA));
                for (String target : new String[]{"10.0.0.1", "127.0.0.1", "169.254.169.254", "224.1.1.1",
                        "192.168.49.1", "100.64.0.1", "fc00::1", "::1", "fe80::1", "2001:db8::1"})
                    send(laptop, relay, frame(token, 17, target, 53, 12, DATA));
                send(laptop, relay, frame(token, 17, "8.8.8.8", 0, 1, DATA));
                send(laptop, relay, frame(token, 6, "8.8.8.8", 443, 1, DATA));
                send(laptop, relay, Arrays.copyOf(packet, 26));
                send(laptop, relay, frame(token, 17, "8.8.8.8", 53, 12, new byte[1451]));
                byte[] mapped = frame(token, 17, "2606:4700:4700::1111", 53, 12, DATA);
                Arrays.fill(mapped, 24, 34, (byte)0);
                mapped[34] = mapped[35] = -1;
                Arrays.fill(mapped, 36, 40, (byte)8);
                send(laptop, relay, mapped);
                silent(sink);
                assert link.opens.get() == 0 && gate.tx == 0;
                send(laptop, relay, packet);
                DatagramPacket destination = receive(sink, DATA);
                DatagramChannel dns = link.latest;
                other.send(destination);
                sink.send(new DatagramPacket(new byte[1451], 1451, destination.getSocketAddress()));
                silent(laptop);
                sink.send(destination);
                receive(laptop, packet);
                assert gate.tx == DATA.length && gate.rx == DATA.length;
                send(other, relay, packet);
                send(laptop, relay, frame(token, 17, "1.1.1.1", 53, 12, DATA));
                send(laptop, relay, frame(token, 17, "8.8.8.8", 443, 12, DATA));
                silent(sink);
                send(laptop, relay, packet);
                assert receive(sink, DATA).getPort() == destination.getPort() && link.opens.get() == 1;
                byte[] v6 = frame(token, 17, "2606:4700:4700::1111", 65535, -1, DATA);
                send(laptop, relay, v6);
                sink.send(receive(sink, DATA));
                receive(laptop, v6);
                assert link.opens.get() == 2;
                byte[] mtu = frame(token, 17, "2606:4700:4700::1111", 65535, -1, new byte[1450]);
                send(laptop, relay, mtu);
                sink.send(receive(sink, new byte[1450]));
                receive(laptop, mtu);

                byte[] ping = echoBody(new byte[]{8,0,0,0,42,77,0,1,1,2,3}, true);
                assert TunnelDatagrams.checksum(ping) == 0;
                byte[] echo = frame(token, 1, "8.8.8.8", 0, 9, ping);
                send(laptop, relay, echo);
                receive(laptop, frame(token, 1, "8.8.8.8", 0, 9, echoBody(ping, false)));
                byte[] bad = echo.clone();
                bad[bad.length - 1] ^= 1;
                send(laptop, relay, bad);
                send(laptop, relay, frame(token, 1, "192.168.0.1", 0, 9, ping));
                send(laptop, relay, frame(token, 1, "8.8.8.8", 1, 9, ping));
                send(laptop, relay, frame(token, 1, "8.8.8.8", 0, 9, echoBody(ping, false)));
                silent(laptop);
                assert link.echoes.get() == 1;
                for (int mode = 1; mode <= 2; mode++) {
                    link.mode = mode;
                    send(laptop, relay, echo);
                    silent(laptop);
                }
                assert link.echoes.get() == 3;

                gate.remaining = DATA.length - 1;
                send(laptop, relay, packet);
                sink.send(destination);
                silent(sink);
                silent(laptop);
                assert gate.remaining == DATA.length - 1;
                gate.remaining = DATA.length;
                send(laptop, relay, packet);
                sink.send(receive(sink, DATA));
                silent(laptop);
                assert gate.exhausted() && relay.token(IP) == null;
                gate.remaining = 100000;
                link.mode = 3;
                send(laptop, relay, echo);
                assert link.entered.await(2, TimeUnit.SECONDS);
                gate.state = LocalProxy.State.BLOCKED;
                http.disconnect(IP);
                assert relay.token(IP) == null;
                gate.state = LocalProxy.State.APPROVED;
                String fresh = relay.token(IP);
                assert !token.equals(fresh);
                link.release.countDown();
                send(laptop, relay, packet);
                sink.send(destination);
                silent(laptop);
                silent(sink);
                assert !dns.isOpen();
                int before = link.opens.get();
                for (int id = 0; id < 64; id++) {
                    send(laptop, relay, frame(fresh, 17, "1.1.1.1", 443, id, DATA));
                    receive(sink, DATA);
                }
                send(laptop, relay, frame(fresh, 17, "1.1.1.1", 443, 65, DATA));
                silent(sink);
                assert link.opens.get() == before + 64;
            }
            assert server.token(IP) == null && !link.latest.isOpen();
        }
        System.out.println("TunnelDatagrams PASS: cookies, pinned UDP v4/v6, ICMP integrity, quota, revocation, capacity and shutdown");
    }
}
