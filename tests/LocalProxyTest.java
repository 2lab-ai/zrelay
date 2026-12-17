package ai.twolab.relay;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.SocketException;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;

/** Uses only loopback sockets. The test Dialer never resolves names or leaves this host. */
public final class LocalProxyTest {
    private static final String EOL = "\r\n";
    private static final String CONNECT = "CONNECT test.invalid:443 HTTP/1.1\r\nHost: test.invalid:443\r\n\r\n";
    private static final String GET = "GET http://test.invalid/ HTTP/1.1\r\nHost: test.invalid\r\n";
    private static final String PREFIX = "HTTP/1.1 ";
    private static final String LOCAL_IP = "127.0.0.1";
    private static final AtomicInteger dials = new AtomicInteger();
    private static final AtomicLong up = new AtomicLong(), down = new AtomicLong();
    private static volatile boolean approved;

    private static void check(boolean ok, String detail) {
        if (!ok) throw new AssertionError(detail);
    }

    private static Socket request(int port, String text) throws IOException {
        Socket client = new Socket(LOCAL_IP, port);
        client.setSoTimeout(3500);
        send(client, text);
        return client;
    }

    private static void send(Socket socket, String text) throws IOException {
        socket.getOutputStream().write(text.getBytes(StandardCharsets.ISO_8859_1));
    }

    private static String read(Socket s, int size) throws IOException {
        InputStream in = s.getInputStream();
        ByteArrayOutputStream result = new ByteArrayOutputStream();
        int n;
        while (result.size() < size && (n = in.read()) >= 0) result.write(n);
        return result.toString("ISO-8859-1");
    }

    private static void status(int port, String text, int code) throws IOException {
        try (Socket c = request(port, text)) {
            String response = read(c, 4096);
            check(response.startsWith(PREFIX + code), "Expected status " + code + ", got " + response);
            if (text.startsWith("GET / HTTP/1.1") && (code == 403 || code == 200)) {
                check(response.contains(LOCAL_IP), "The laptop cannot identify its own approval request");
                if (code == 200) check(response.contains(Integer.toString(port)), "Missing proxy port");
            }
        }
    }

    private static void closed(Socket s) throws IOException {
        try { check(s.getInputStream().read() == -1, "Socket still open"); }
        catch (SocketException reset) { /* FIN or RST are both acceptable here. */ }
    }

    private static void rejectMalformed(int port) throws IOException {
        String[] bad = {
            "CONNECT test.invalid:22 HTTP/1.1\r\nHost: test.invalid:22\r\n\r\n",
            "CONNECT test.invalid:443/a HTTP/1.1\r\nHost: test.invalid:443\r\n\r\n",
            "GET http://test.invalid:81/ HTTP/1.1\r\nHost: test.invalid\r\n\r\n",
            "GET http://user@test.invalid/ HTTP/1.1\r\nHost: test.invalid\r\n\r\n",
            "GET http://test.invalid/ HTTP/1.1\r\nHost: other.invalid\r\n\r\n",
            "GET / HTTP/1.1\r\nHost: test.invalid\r\n\r\n",
            GET + "Host: test.invalid\r\n\r\n",
            GET + "Content-Length: 1\r\nContent-Length: 2\r\n\r\n",
            GET + "Content-Length: -1\r\n\r\n",
            GET + "Content-Length: 9999999999999999999\r\n\r\n",
            GET + "Transfer-Encoding: chunked\r\nContent-Length: 0\r\n\r\n",
            GET + " transfer-encoding: chunked\r\n\r\n",
            GET + "Connection: Content-Length\r\n\r\n",
            GET + "X-Value: x\nInjected: bad\r\n\r\n",
            GET + "Bad Name: x\r\n\r\n",
            GET + "X-Long: " + new String(new char[32768]).replace('\0', 'x') + "\r\n\r\n"
        };
        for (String message : bad) status(port, message, 400);
    }

    private static void plain(int port, ServerSocket upstream) throws IOException {
        String raw = "POST http://test.invalid:80/a%20b?q=1 HTTP/1.1\r\nHost: test.invalid:80\r\n"
                + "Content-Length: 4\r\nProxy-Authorization: secret\r\nConnection: keep-alive, X-Hop\r\n"
                + "X-Hop: strip\r\nForwarded: strip\r\nX-Forwarded-For: strip\r\nAccept: */*\r\n\r\n"
                + "test" + GET + EOL;
        String expected = "POST /a%20b?q=1 HTTP/1.1\r\nHost: test.invalid\r\nConnection: close\r\n"
                + "Content-Length: 4\r\nAccept: */*\r\n\r\ntest";
        String response = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok";
        try (Socket c = request(port, raw); Socket u = upstream.accept()) {
            u.setSoTimeout(3500);
            check(expected.equals(read(u, expected.length())), "Incorrect HTTP rewrite");
            send(u, response);
            u.shutdownOutput();
            check(response.equals(read(c, 4096)), "Incorrect HTTP response");
            closed(u);
            check(up.get() == expected.length() && down.get() == response.length(), "HTTP byte accounting");
        }
    }

    private static void tunnel(LocalProxy proxy, ServerSocket upstream) throws IOException {
        long up0 = up.get(), down0 = down.get();
        String established = "HTTP/1.1 200 Connection Established\r\n\r\n";
        try (Socket c = request(proxy.port(), CONNECT + "abc"); Socket u = upstream.accept()) {
            u.setSoTimeout(3500);
            check(established.equals(read(c, established.length())), "CONNECT not established");
            check(read(u, 3).equals("abc"), "Early tunnel bytes lost");
            send(u, "xyz");
            check(read(c, 3).equals("xyz"), "Missing downlink");
            send(c, "22");
            check(read(u, 2).equals("22"), "Missing uplink");
            // The OS can release a reader just before the forwarding thread updates counters.
            for (int i=0; i<150 && (up.get()<up0+5 || down.get()<down0+3); i++) {
                try { Thread.sleep(5); }
                catch (InterruptedException e) { Thread.currentThread().interrupt(); throw new IOException(e); }
            }
            approved = false;
            proxy.disconnect(LOCAL_IP);
            closed(c);
            closed(u);
            check(up.get() == up0 + 5 && down.get() == down0 + 3, "Tunnel byte accounting");
        }
        status(proxy.port(), CONNECT, 403);
    }

    public static void main(String[] args) throws Exception {
        Inet4Address local = (Inet4Address)InetAddress.getByName(LOCAL_IP);
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            @Override public boolean allowed(String ip) { return approved && LOCAL_IP.equals(ip); }
            @Override public void bytes(String ip, long out, long in) {
                up.addAndGet(out);
                down.addAndGet(in);
            }
        };
        int port;
        try (ServerSocket upstream = new ServerSocket(0, 5, local)) {
            upstream.setSoTimeout(3500);
            LocalProxy.Dialer dialer = (host, destination) -> {
                dials.incrementAndGet();
                if ("fail.invalid".equals(host)) throw new IOException("Rejected upstream");
                check(host.equals("test.invalid"), "Unexpected host");
                check(destination == (dials.get() == 1 ? 80 : 443), "Unexpected port");
                return new Socket(local, upstream.getLocalPort());
            };
            try {
                new LocalProxy((Inet4Address)InetAddress.getByName("0.0.0.0"), 0, gate, dialer).close();
                throw new AssertionError("Wildcard bind accepted");
            } catch (IllegalArgumentException expected) { }
            Socket stalled;
            try (LocalProxy proxy = new LocalProxy(local, 0, gate, dialer)) {
                port = proxy.port();
                String setup = "GET / HTTP/1.1\r\nHost: " + LOCAL_IP + ":" + port + "\r\n\r\n";
                status(port, setup, 403);
                status(port, CONNECT, 403);
                status(port, GET + EOL, 403);
                approved = true;
                status(port, setup, 200);
                rejectMalformed(port);
                check(dials.get() == 0, "Denied, malformed or setup request escaped");
                plain(port, upstream);
                tunnel(proxy, upstream);
                check(dials.get() == 2, "Unexpected external request");
                approved = true;
                status(port, GET.replace("test.invalid", "fail.invalid") + EOL, 502);
                stalled = request(port, "GET ");
                status(port, setup, 200);
            }
            try { closed(stalled); } finally { stalled.close(); }
            try {
                request(port, "").close();
                throw new AssertionError("Server remained open after close()");
            } catch (IOException expected) { }
        }
        System.out.println("LocalProxyTest PASS: local approvals, framing, HTTP, CONNECT, usage, revocation, errors and shutdown");
    }
}
