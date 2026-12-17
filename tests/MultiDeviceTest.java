package ai.twolab.relay;

import java.io.DataInputStream;
import java.io.IOException;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.atomic.AtomicInteger;

/** Three real client source addresses on Linux loopback. No external DNS or routing. */
public final class MultiDeviceTest {
    private static final String CONNECT =
            "CONNECT test.invalid:443 HTTP/1.1\r\nHost: test.invalid:443\r\n\r\n";
    private static final String ESTABLISHED = "HTTP/1.1 200 Connection Established\r\n\r\n";
    private static final String[] IPS = {"127.0.0.2", "127.0.0.3", "127.0.0.4"};

    private static void check(boolean ok, String detail) {
        if (!ok) throw new AssertionError(detail);
    }

    // Map the loopback peer to the corresponding host on a test AP only at the policy boundary.
    private static String ap(String ip) {
        check(ip.startsWith("127.0.0."), "Non-loopback peer");
        return "192.168.49." + ip.substring("127.0.0.".length());
    }

    private static final class Gate implements LocalProxy.Gate {
        final NetworkPolicy policy;
        Gate() throws IOException {
            policy = new NetworkPolicy((Inet4Address) InetAddress.getByName("192.168.49.1"),
                    24, System::currentTimeMillis);
        }
        public boolean local(String ip) { return policy.local(ap(ip)); }
        public LocalProxy.State status(String ip, boolean register) { return policy.status(ap(ip), register); }
        public boolean allowed(String ip) { return policy.allowed(ap(ip)); }
        public void bytes(String ip, long up, long down) { policy.bytes(ap(ip), up, down); }
    }

    private static Socket connect(String ip, int port) throws IOException {
        Socket s = new Socket();
        s.bind(new InetSocketAddress(ip, 0));
        s.connect(new InetSocketAddress("127.0.0.1", port), 3500);
        s.setSoTimeout(3500);
        return s;
    }

    private static void send(Socket s, String bytes) throws IOException {
        s.getOutputStream().write(bytes.getBytes(StandardCharsets.US_ASCII));
    }

    private static void expect(Socket s, String expected) throws IOException {
        byte[] bytes = new byte[expected.length()];
        new DataInputStream(s.getInputStream()).readFully(bytes);
        check(Arrays.equals(bytes, expected.getBytes(StandardCharsets.US_ASCII)), "Expected " + expected);
    }

    private static void denied(LocalProxy proxy, String ip, String request) throws IOException {
        try (Socket s = connect(ip, proxy.port())) {
            send(s, request);
            expect(s, "HTTP/1.1 403 ");
        }
    }

    private static void closed(Socket s) throws IOException {
        try { check(s.getInputStream().read() == -1, "Revoked socket forwarded data"); }
        catch (SocketException reset) { /* A reset also closes the tunnel. Timeout must fail. */ }
    }

    private static void pending(LocalProxy proxy, Gate gate) throws IOException {
        check(gate.policy.snapshot().isEmpty(), "Grants survived a session");
        for (String ip : IPS) {
            denied(proxy, ip, CONNECT);
            check(gate.status(ip, false) == LocalProxy.State.PENDING, "Missing pending " + ip);
            check(proxy.diagnostics(ip).startsWith("Requests 0 "), "Stale diagnostics " + ip);
        }
        check(gate.policy.snapshot().size() == IPS.length, "Independent registrations");
    }

    private static void totals(Gate gate, int index, int up, int down) throws InterruptedException {
        // A read can finish just before the proxy worker calls Gate.bytes.
        for (int attempt = 0; attempt < 200; attempt++) {
            for (NetworkPolicy.Client c : gate.policy.snapshot()) {
                if (c.ip.equals(ap(IPS[index])) && c.tx == up && c.rx == down) return;
            }
            Thread.sleep(5);
        }
        throw new AssertionError("Wrong counters for " + IPS[index] + ", expected " + up + "/" + down);
    }

    public static void main(String[] args) throws Exception {
        if (!"Linux".equals(System.getProperty("os.name"))) {
            System.out.println("MultiDeviceTest SKIP: requires Linux 127/8 loopback");
            return;
        }
        Inet4Address loop = (Inet4Address) InetAddress.getByName("127.0.0.1");
        AtomicInteger dials = new AtomicInteger();
        try (ServerSocket origin = new ServerSocket(0, 8, loop)) {
            origin.setSoTimeout(3500);
            LocalProxy.Dialer dialer = (host, port) -> {
                dials.incrementAndGet();
                return new Socket(loop, origin.getLocalPort());
            };
            Gate gate = new Gate();
            Socket[] client = new Socket[3], server = new Socket[3];
            String[] upload = {"A", "BB", "CCC"}, download = {"aaaaaa", "bbbbb", "cccc"};
            try (LocalProxy proxy = new LocalProxy(loop, 0, gate, dialer)) {
                pending(proxy, gate);
                for (int i = 0; i < 3; i++) {
                    String ip = IPS[i];
                    if (i > 0) denied(proxy, ip, CONNECT); // Approval of another IP must not help.
                    check(gate.policy.set(ap(ip), true), "Approve " + ip);
                    client[i] = connect(ip, proxy.port());
                    send(client[i], CONNECT);
                    expect(client[i], ESTABLISHED);
                    server[i] = origin.accept();
                    server[i].setSoTimeout(3500);
                }
                for (int i = 0; i < 3; i++) {
                    send(client[i], upload[i]);
                    send(server[i], download[i]);
                }
                for (int i = 0; i < 3; i++) {
                    expect(server[i], upload[i]);
                    expect(client[i], download[i]);
                    totals(gate, i, upload[i].length(), download[i].length());
                    check(proxy.diagnostics(IPS[i]).equals("Requests 1 · TCP 1 · Reply 1"), IPS[i]);
                }
                String revoked = IPS[1];
                check(gate.policy.set(ap(revoked), false), "Revoke middle laptop");
                proxy.disconnect(revoked);
                closed(client[1]);
                closed(server[1]);
                denied(proxy, revoked, CONNECT);
                denied(proxy, revoked, "GET /diagnostics HTTP/1.1\r\nHost: 127.0.0.1:" + proxy.port() + "\r\n\r\n");
                check(proxy.diagnostics(revoked).startsWith("Requests 0 "), "Revocation retained diagnostics");
                for (int i : new int[]{0, 2}) {
                    send(client[i], upload[i]);
                    expect(server[i], upload[i]);
                    send(server[i], download[i]);
                    expect(client[i], download[i]);
                    totals(gate, i, 2 * upload[i].length(), 2 * download[i].length());
                    check(proxy.diagnostics(IPS[i]).equals("Requests 1 · TCP 1 · Reply 1"), IPS[i]);
                }
                totals(gate, 1, 2, 5);
            } finally {
                gate.policy.close();
                for (Socket s : client) if (s != null) s.close();
                for (Socket s : server) if (s != null) s.close();
            }
            Gate next = new Gate();
            try (LocalProxy proxy = new LocalProxy(loop, 0, next, dialer)) {
                pending(proxy, next);
            }
            check(dials.get() == 3, "Denied request reached origin");
        }
        System.out.println("MultiDeviceTest PASS: 3 IPs, isolated counters, revoke one, retain two, fresh approvals");
    }
}
