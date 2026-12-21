package ai.twolab.relay;

import java.io.*;
import java.lang.reflect.Field;
import java.net.*;
import java.nio.channels.SocketChannel;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicInteger;

/** Actual policy, quota and listener. Only the private subnet and uplink are simulated. */
public final class GuestScopeTest implements AutoCloseable {
    private static final String IP = "127.0.0.1";
    private static final String GET = "GET http://site.invalid/page HTTP/1.1\r\nHost: site.invalid\r\n\r\n";
    private static final String HEAD = GET.replace("GET ", "HEAD ");
    private static final String HTTPS = tunnel("CONNECT", 443);
    private static final String NONCE = "0123456789abcdef0123456789abcdef";
    private final NetworkPolicy policy;
    private final SessionMeter meter;
    private final LocalProxy proxy;
    private final ServerSocket origin;
    private final AtomicInteger dials = new AtomicInteger(), proofs = new AtomicInteger();
    private volatile long now;
    private volatile Runnable duringDial;
    private volatile InetSocketAddress udpPeer;
    private final String local;

    private GuestScopeTest(boolean http, boolean https, boolean allApps, int waitMillis) throws Exception {
        Inet4Address loop = (Inet4Address) InetAddress.getByName(IP);
        policy = new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),
                24, () -> now, 1, waitMillis);
        // A test-only AP remap keeps both production Gate implementations in the path.
        Field host = NetworkPolicy.class.getDeclaredField("host");
        host.setAccessible(true);
        host.setInt(policy, 0x7f000002);
        assert policy.local(IP);
        meter = new SessionMeter(policy, 1);
        origin = new ServerSocket(0, 8, loop);
        origin.setSoTimeout(3000);
        MuxServer.Connector mux = new MuxServer.Connector() {
            public SocketChannel tcp(InetAddress ip, int port) { throw new AssertionError(); }
            public MuxServer.UdpRoute udp(InetAddress ip, int port) { throw new AssertionError(); }
        };
        proxy = new LocalProxy(loop, 0, meter, (h, p) -> {
            dials.incrementAndGet();
            assert h.equals("site.invalid");
            Runnable change = duringDial;
            if (change != null) change.run();
            return new Socket(loop, origin.getLocalPort());
        }, http, https, false, 16, null, ConnectDownloads.NONE, true, (h, p) -> {
            dials.incrementAndGet();
            if (udpPeer == null) throw new IOException("unexpected UDP");
            return new LocalProxy.UdpEndpoint(new DatagramSocket(0, loop), udpPeer);
        }, h -> { dials.incrementAndGet(); return () -> 1000; }, allApps ? mux : null);
        proxy.setDiscoveryResponder((request, ip) -> {
            if (ip != null) proofs.incrementAndGet();
            return "test".getBytes(StandardCharsets.US_ASCII);
        });
        local = " HTTP/1.1\r\nHost: " + IP + ":" + proxy.port() + "\r\n\r\n";
    }
    public void close() {
        policy.close();
        proxy.close();
        try { origin.close(); } catch (IOException ignored) {}
    }

    private static String tunnel(String method, int port) {
        return method + " site.invalid:" + port + " HTTP/1.1\r\nHost: site.invalid:" + port + "\r\n\r\n";
    }
    private String proof() {
        return "GET /discover/" + NONCE + local.replace("Host:", "X-ZRelay-Check: approval\r\nHost:");
    }
    private Socket send(String wire) throws IOException {
        Socket c = new Socket(IP, proxy.port());
        c.setSoTimeout(3000);
        c.getOutputStream().write(wire.getBytes(StandardCharsets.US_ASCII));
        return c;
    }
    private static String header(Socket c) throws IOException {
        StringBuilder text = new StringBuilder();
        int tail = 0;
        while (tail != 0x0d0a0d0a) {
            int b = c.getInputStream().read();
            if (b < 0 || text.length() > 16384) throw new EOFException("missing header");
            tail = tail << 8 | b;
            text.append((char)b);
        }
        return text.toString();
    }
    private static String expect(Socket c, int code) throws IOException {
        String headers = header(c);
        assert headers.startsWith("HTTP/1.1 " + code + " ") : headers;
        return headers;
    }
    private String response(String wire, int code) throws IOException {
        try (Socket c = send(wire)) {
            String head = expect(c, code);
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] buf = new byte[4096];
            int n;
            while ((n = c.getInputStream().read(buf)) != -1) out.write(buf, 0, n);
            if (wire.startsWith("HEAD ")) assert out.size() == 0;
            return head + out.toString("UTF-8");
        }
    }
    private void noExtendedAccess() throws IOException {
        int before = dials.get();
        for (String wire : new String[]{tunnel("CONNECT", 80), tunnel("CONNECT", 22),
                tunnel("ZUDP", 443), tunnel("ZPING", 0), "ZMUX /mux" + local, proof()})
            assert !response(wire, 403).contains("X-ZRelay-");
        assert before == dials.get() && proofs.get() == 0;
        String status = response("GET /status" + local, 200);
        assert status.endsWith("\r\n\r\nweb") && !status.contains("X-ZRelay-") : status;
    }
    private void www(Socket client, String method) throws IOException {
        try (Socket o = origin.accept()) {
            o.setSoTimeout(3000);
            assert header(o).startsWith(method + " /page HTTP/1.1\r\n");
            o.getOutputStream().write("HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n"
                    .getBytes(StandardCharsets.US_ASCII));
            o.shutdownOutput();
            expect(client, 204);
        }
    }
    private void connected(Socket client, boolean full) throws IOException {
        try (Socket o = origin.accept()) {
            o.setSoTimeout(3000);
            assert expect(client, 200).contains("X-ZRelay-Capacity:") == full;
            client.getOutputStream().write(42);
            assert o.getInputStream().read() == 42;
            o.getOutputStream().write(43);
            assert client.getInputStream().read() == 43;
        }
    }
    private NetworkPolicy.Client row() {
        assert policy.snapshot().size() == 1;
        return policy.snapshot().get(0);
    }
    private void webAndFull() throws Exception {
        response("HEAD /guest" + local, 200);
        response("GET /proxy.pac" + local, 200);
        response("POST /guest" + local, 400);
        response("GET /guest" + local.replace(IP, "wrong.invalid"), 400);
        assert policy.snapshot().isEmpty();
        String page = response("GET /guest" + local, 200);
        assert page.contains("data-state=\"pending\"") && page.contains(IP) && page.contains("/proxy.pac");
        assert !page.contains("/connect/") && row().needsApproval();
        assert policy.approve(IP, null) && meter.active(IP) && !meter.full(IP);
        assert response("GET /guest" + local, 200).contains("data-state=\"approved\"");
        noExtendedAccess();
        try (Socket c = send(GET)) { www(c, "GET"); }
        try (Socket c = send(HTTPS)) { connected(c, false); }
        assert dials.get() == 2 && meter.total() > 0 && meter.remaining() < 1_000_000;
        assert policy.identify(IP, "verified", false) && row().needsApproval();
        assert !policy.approve(IP, null) && !policy.approve(IP, "stale");
        noExtendedAccess();
        assert policy.approve(IP, "verified") && meter.full(IP);
        assert response(proof(), 200).endsWith("test") && proofs.get() == 1;
        assert response("GET /status" + local, 200).contains("X-ZRelay-Mux: 1\r\n");
        try (Socket c = send("ZMUX /mux" + local)) { expect(c, 200); }
        try (Socket c = send(tunnel("CONNECT", 22))) { connected(c, true); }
        response(tunnel("ZPING", 0), 200);
        assert policy.set(IP, false);
        proxy.disconnect(IP);
        assert !meter.full(IP) && !policy.approve(IP, "verified");
        response("ZMUX /mux" + local, 403);
        response(proof(), 403);
        response(HTTPS, 403);
        assert policy.unblock(IP) && policy.approve(IP, null);
        meter.reserve((int)meter.remaining());
        response(HTTPS, 403);
        assert response("GET /guest" + local, 200).contains("data-state=\"exhausted\"");
    }
    // Wait for worker admission under the same monitor as the production counter.
    private void awaitWaiters(int count) throws Exception {
        Field waiting = NetworkPolicy.class.getDeclaredField("waiting");
        waiting.setAccessible(true);
        long deadline = System.nanoTime() + 2_000_000_000L;
        while (System.nanoTime() < deadline) {
            synchronized (policy) { if (waiting.getInt(policy) == count) return; }
            Thread.sleep(2);
        }
        throw new AssertionError("expected " + count + " web waiters");
    }
    private void firstRequest(String wire) throws Exception {
        try (Socket client = send(wire)) {
            awaitWaiters(1);
            assert row().needsApproval() && dials.get() == 0 && meter.total() == 0;
            assert policy.approve(IP, null);
            if (wire.equals(HTTPS)) connected(client, false);
            else www(client, wire.split(" ")[0]);
        }
    }
    private void limitedWait() throws Exception {
        response(GET.replace("GET ", "POST "), 403);
        response(GET.replace("Host:", "Content-Length: 1\r\nHost:") + "x", 403);
        response(tunnel("CONNECT", 22), 403);
        response(tunnel("ZUDP", 443), 403);
        response(tunnel("ZPING", 0), 403);
        assert dials.get() == 0;
        try (Socket a = send(GET); Socket b = send(HEAD); Socket c = send(HTTPS); Socket d = send(HTTPS)) {
            awaitWaiters(4);
            response(GET, 403);
            assert response("GET /status" + local, 200).endsWith("pending");
            NetworkPolicy.Client stale = row();
            assert policy.set(IP, false);
            for (Socket s : new Socket[]{a,b,c,d}) expect(s, 403);
            response(HTTPS, 403);
            assert policy.unblock(IP) && !policy.matches(stale) && !policy.approveManual(stale);
        }
        try (Socket s = send(HTTPS)) {
            awaitWaiters(1);
            NetworkPolicy.Client guest = row();
            assert policy.identify(IP, "verified", false);
            assert !policy.matches(guest) && !policy.approveManual(guest) && !policy.approve(IP, null);
            expect(s, 403);
        }
        assert dials.get() == 0;
    }
    private void restricted() throws Exception {
        assert !policy.allowed(IP);
        NetworkPolicy.Client stale = row();
        now += 180_000;
        policy.expire();
        assert !policy.allowed(IP) && !policy.matches(stale) && !policy.approveManual(stale);
        assert policy.approve(IP, null);
        now += 59_999;
        response(HTTPS, 403);
        noExtendedAccess();
        now++;
        assert !meter.active(IP) && !policy.expire().isEmpty();
        assert row().scope == NetworkPolicy.Scope.NONE;
        assert dials.get() == 0;
    }
    private void interrupted() throws Exception {
        try (Socket c = send(GET)) {
            awaitWaiters(1);
            policy.close();
            awaitWaiters(0);
            assert c.getInputStream().read() == -1;
            assert dials.get() == 0;
        }
    }
    private void changedDuringDial() throws Exception {
        policy.status(IP, true);
        assert !policy.allowed(IP) && policy.identify(IP, "verified", true) && meter.full(IP);
        duringDial = () -> {
            assert policy.set(IP, false) && policy.unblock(IP) && policy.approve(IP, null);
        };
        try (Socket c = send(tunnel("CONNECT", 22)); Socket o = origin.accept()) {
            o.setSoTimeout(3000);
            assert c.getInputStream().read() == -1 && o.getInputStream().read() == -1;
            assert meter.active(IP) && !meter.full(IP) && meter.total() == 0;
        }
    }
    // Exercise a channel-backed listener on ART. Let the upload worker block in
    // its next read before replying, as it would after a TLS ClientHello.
    private void idleUploadReply() throws Exception {
        response("GET /guest" + local, 200);
        assert policy.approve(IP, null);
        try (Socket c = send(HTTPS); Socket o = origin.accept()) {
            o.setSoTimeout(3000);
            assert expect(c, 200).contains("Connection Established");
            c.getOutputStream().write(21);
            assert o.getInputStream().read() == 21;
            Thread.sleep(120);
            byte[] data = new byte[8192], received = new byte[data.length];
            new java.util.Random(42).nextBytes(data);
            DataInputStream fromRelay = new DataInputStream(c.getInputStream());
            for (int i = 0; i < 16; i++) {
                o.getOutputStream().write(data);
                fromRelay.readFully(received);
                assert java.util.Arrays.equals(data, received);
            }
            o.shutdownOutput();
            assert fromRelay.read() == -1;
            c.getOutputStream().write(22);
            c.shutdownOutput();
            assert o.getInputStream().read() == 22 && o.getInputStream().read() == -1;
            assert meter.total() == 131074;
        }
    }
    private void idleDatagramReply() throws Exception {
        policy.status(IP, true);
        assert policy.identify(IP, "verified", false) && policy.approve(IP, "verified");
        try (DatagramSocket peer = new DatagramSocket(0, InetAddress.getByName(IP))) {
            peer.setSoTimeout(3000);
            udpPeer = (InetSocketAddress)peer.getLocalSocketAddress();
            try (Socket c = send(tunnel("ZUDP", 443))) {
                expect(c, 200);
                c.getOutputStream().write(new byte[]{0, 1, 12});
                DatagramPacket packet = new DatagramPacket(new byte[8], 8);
                peer.receive(packet);
                assert packet.getLength() == 1 && packet.getData()[0] == 12;
                Thread.sleep(120);
                peer.send(packet);
                DataInputStream fromRelay = new DataInputStream(c.getInputStream());
                assert fromRelay.readUnsignedShort() == 1 && fromRelay.readUnsignedByte() == 12;
            }
        }
    }
    public static void main(String[] args) throws Exception {
        boolean checks = false;
        assert checks = true;
        if (!checks) throw new AssertionError("Enable Java assertions or D8 --force-enable-assertions");
        boolean duplex = args.length == 1 && args[0].equals("--duplex");
        int failures = 0;
        for (boolean udp : new boolean[]{false, true}) {
            String protocol = udp ? "ZUDP" : "WEB CONNECT";
            try (GuestScopeTest f = new GuestScopeTest(true, true, true, 0)) {
                if (udp) f.idleDatagramReply();
                else f.idleUploadReply();
                System.out.println(protocol + " PASS: reply during idle upload");
            } catch (SocketTimeoutException timeout) {
                if (!duplex) throw timeout;
                System.out.println(protocol + " FAIL: " + timeout);
                failures++;
            }
        }
        if (duplex) {
            if (failures > 0) System.exit(1);
            return;
        }
        try (GuestScopeTest f = new GuestScopeTest(true, true, true, 0)) { f.webAndFull(); }
        for (String wire : new String[]{GET, HEAD, HTTPS})
            try (GuestScopeTest f = new GuestScopeTest(true, true, true, 10_000)) { f.firstRequest(wire); }
        try (GuestScopeTest f = new GuestScopeTest(true, true, true, 10_000)) { f.limitedWait(); }
        try (GuestScopeTest f = new GuestScopeTest(true, true, true, 10_000)) { f.interrupted(); }
        try (GuestScopeTest f = new GuestScopeTest(true, true, true, 0)) { f.changedDuringDial(); }
        try (GuestScopeTest f = new GuestScopeTest(true, true, false, 0)) {
            f.response(GET, 403);
            assert f.policy.approve(IP, null);
            assert f.response("GET /status" + f.local, 200).endsWith("approved");
            f.response(tunnel("CONNECT", 22), 403);
        }
        try (GuestScopeTest f = new GuestScopeTest(true, false, true, 0)) { f.restricted(); }
        try (GuestScopeTest f = new GuestScopeTest(false, true, false, 0)) {
            f.response(tunnel("CONNECT", 22), 403);
            assert f.policy.approveManual(f.row()) && f.meter.full(IP);
            try (Socket c = f.send(tunnel("CONNECT", 22))) { f.connected(c, true); }
        }
        try (GuestScopeTest f = new GuestScopeTest(false, true, true, 0)) {
            f.response(HTTPS, 403);
            assert f.policy.approve(IP, null);
            f.response(GET, 403);
            assert f.dials.get() == 0;
        }
        try (GuestScopeTest f = new GuestScopeTest(true, true, true, 100)) {
            f.response(HTTPS, 403);
            assert f.row().needsApproval() && f.dials.get() == 0;
        }
        System.out.println("GuestScope PASS: first GET/HEAD/CONNECT resume, bounded wait, WEB, FULL, stale IP, meter, expiry and revoke");
    }
}
