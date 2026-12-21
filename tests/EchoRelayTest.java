package ai.twolab.relay;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicInteger;

/** The native tests verify actual packets. Here we control DNS, the grant and the probe result. */
public final class EchoRelayTest implements LocalProxy.Gate {
    private volatile boolean approved;
    private volatile long lastUp, lastDown;
    private final AtomicInteger sends = new AtomicInteger();
    private final Inet4Address loop = (Inet4Address) InetAddress.getByName("127.0.0.1");
    private final SessionMeter meter = new SessionMeter(this, 1);

    private EchoRelayTest() throws Exception {}
    public boolean local(String ip) { return ip.equals(loop.getHostAddress()); }
    public boolean allowed(String ip) { return approved; }
    public boolean full(String ip) { return active(ip); }
    public LocalProxy.State status(String ip, boolean register) {
        return approved ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
    }
    public void bytes(String ip, long up, long down) {
        lastUp = up;
        lastDown = down;
    }

    private LocalProxy.Echo resolve(String host) throws IOException {
        if (host.equals("blocked.invalid")) throw new LocalProxy.DialFailure(LocalProxy.Problem.ADDRESS);
        if (host.equals("revoke.invalid")) approved = false;
        return () -> {
            sends.incrementAndGet();
            if (host.equals("timeout.invalid")) return IcmpEcho.result(-2);
            if (host.equals("denied.invalid")) return IcmpEcho.result(-1);
            if (host.equals("receive-error.invalid")) return IcmpEcho.result(-3);
            if (host.equals("late.invalid")) approved = false;
            return IcmpEcho.result(1875);
        };
    }

    private LocalProxy open(boolean enabled) throws IOException {
        return new LocalProxy(loop, 0, meter, (h,p) -> {throw new AssertionError("TCP fallback");},
                false, true, false, 16, null, ConnectDownloads.NONE, enabled, null, this::resolve);
    }

    private void request(LocalProxy server, String dest, int status) throws IOException {
        try (Socket s = new Socket(loop, server.port())) {
            s.setSoTimeout(3000);
            DataOutputStream out = new DataOutputStream(s.getOutputStream());
            out.writeBytes("ZPING " + dest + " HTTP/1.1\r\nHost: " + dest + "\r\n\r\n");
            BufferedReader in = new BufferedReader(new InputStreamReader(s.getInputStream(), StandardCharsets.UTF_8));
            String line = in.readLine();
            if (status == 0) { assert line == null : line; return; }
            assert line != null && line.startsWith("HTTP/1.1 " + status + " ") : line;
            boolean rtt = false;
            while ((line = in.readLine()) != null) {
                if (line.startsWith("X-ZRelay-RTT-Us:")) {
                    assert line.equals("X-ZRelay-RTT-Us: 1875") && !rtt;
                    rtt = true;
                }
            }
            assert rtt == (status == 200);
        }
    }

    private void run() throws Exception {
        approved = true;
        try (LocalProxy server = open(false)) { request(server, "echo.invalid:0", 403); }
        try (LocalProxy server = open(true)) {
            approved = false;
            request(server, "echo.invalid:0", 403);
            approved = true;
            request(server, "echo.invalid:443", 400);
            request(server, "echo.invalid", 400);
            request(server, "blocked.invalid:0", 502);
            request(server, "revoke.invalid:0", 0);
            assert sends.get() == 0 && meter.total() == 0;
            approved = true;
            request(server, "denied.invalid:0", 502);
            assert meter.remaining() == 1_000_000 && meter.total() == 0;
            request(server, "receive-error.invalid:0", 502);
            assert meter.remaining() == 999_976 && meter.total() == 24;
            assert lastUp == 24 && lastDown == 0;
            request(server, "timeout.invalid:0", 504);
            assert meter.remaining() == 999_952 && meter.total() == 48;
            request(server, "late.invalid:0", 0);
            assert sends.get() == 4;
            approved = true;
            assert meter.reserve(999_856) == 999_856;
            request(server, "[2606:4700:4700::1111]:0", 200);
            assert meter.exhausted() && meter.total() == 144;
            request(server, "echo.invalid:0", 403);
            meter.addGB();
            assert meter.reserve(999_999_953) == 999_999_953;
            request(server, "echo.invalid:0", 403);
            assert sends.get() == 5 && meter.remaining() == 47;
        }
    }
    public static void main(String[] args) throws Exception {
        new EchoRelayTest().run();
        System.out.println("ICMP relay PASS: grant changes, quota, address, denied socket, receive error, timeout and RTT");
    }
}
