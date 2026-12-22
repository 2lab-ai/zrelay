package ai.twolab.relay;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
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
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Uses only loopback sockets. The test Dialer never resolves names or leaves this host. */
public final class LocalProxyTest {
    private static final String EOL = "\r\n";
    private static final String CONNECT = "CONNECT test.invalid:443 HTTP/1.1\r\nHost: test.invalid:443\r\n\r\n";
    private static final String GET = "GET http://test.invalid/ HTTP/1.1\r\nHost: test.invalid\r\n";
    private static final String PREFIX = "HTTP/1.1 ";
    private static final Pattern LENGTH = Pattern.compile("\r\nContent-Length: ([0-9]{1,8})(?=\r\n)");
    private static final String LOCAL_IP = "127.0.0.1";
    private static final AtomicInteger dials = new AtomicInteger();
    private static final AtomicLong up = new AtomicLong(), down = new AtomicLong();
    private static final AtomicInteger registrations = new AtomicInteger(), checks = new AtomicInteger();
    private static volatile boolean approved;
    private static volatile boolean admitLocal = true;
    private static volatile boolean exhausted;
    private static volatile int remaining = -1;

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

    private static String readHeader(DataInputStream in) throws IOException {
        StringBuilder header = new StringBuilder();
        int tail = 0;
        while (tail != 0x0d0a0d0a) {
            check(header.length() < 32768, "Oversized response header");
            int b = in.readUnsignedByte();
            header.append((char)b);
            tail = (tail << 8) | b;
        }
        return header.toString();
    }

    private static String status(int port, String text, int code) throws IOException {
        try (Socket c = request(port, text)) {
            // An oversized request may cause a reset after the complete error response.
            DataInputStream in = new DataInputStream(new BufferedInputStream(c.getInputStream()));
            String header = readHeader(in);
            check(!header.contains("X-ZRelay-Capacity:"), "Capacity outside successful tunnel");
            Matcher length = LENGTH.matcher(header);
            check(length.find(), "Missing Content-Length");
            int size = Integer.parseInt(length.group(1));
            check(size <= 1_048_576 && !length.find(), "Invalid Content-Length");
            boolean head = text.startsWith("HEAD ");
            byte[] body = new byte[head ? 0 : size];
            in.readFully(body);
            if (head) check(in.read() == -1, "HEAD returned a body");
            String response = header + new String(body, StandardCharsets.UTF_8);
            check(response.startsWith(PREFIX + code), "Expected status " + code + ", got " + response);
            if (text.startsWith("GET / HTTP/1.1") && (code == 403 || code == 200)) {
                check(response.contains(LOCAL_IP), "The laptop cannot identify its own approval request");
                if (code == 200) check(response.contains(Integer.toString(port)), "Missing proxy port");
            }
            return response;
        }
    }

    private static String local(int port, String path) {
        return "GET " + path + " HTTP/1.1\r\nHost: " + LOCAL_IP + ":" + port + "\r\n\r\n";
    }

    private static void testDiscovery(LocalProxy proxy) throws IOException {
        int port = proxy.port(), before = registrations.get(), allowed = checks.get(), dialed = dials.get();
        String nonce = "0123456789abcdef0123456789abcdef", path = "/discover/" + nonce;
        String request = local(port, path), proof = "ZR1 " + nonce + " 127.0.0.1 " + port + " proof==";
        status(port, request, 404);
        AtomicInteger calls = new AtomicInteger();
        proxy.setDiscoveryResponder((bytes, ip) -> {
            check(ip == null, "Ordinary liveness requested an approval");
            calls.incrementAndGet();
            check(("ZR1 " + nonce).equals(new String(bytes, StandardCharsets.US_ASCII)), "Wrong challenge");
            return proof.getBytes(StandardCharsets.US_ASCII);
        });
        exhausted = true;
        try {
            String response = status(port, request, 200);
            check(response.contains("Cache-Control: no-store\r\n")
                    && response.contains("Content-Type: text/plain; charset=us-ascii\r\n")
                    && response.endsWith(EOL + EOL + proof), "Invalid discovery response");
            status(port, request.replace("GET ", "HEAD "), 404);
            status(port, request.replace("GET ", "POST "), 400);
            status(port, request.replace(LOCAL_IP, "wrong.invalid"), 400);
            status(port, local(port, "http://" + LOCAL_IP + ":" + port + path), 404);
            for (String malformed : new String[]{path + "?x", path + "/", path + "a", path.substring(0, path.length()-1),
                    path.replace('f', 'F'), path.replace('f', 'g'), path + "#part"}) {
                status(port, local(port, malformed), 404);
            }
            check(calls.get() == 1, "Malformed or non-local request reached signer");
            String auth = request.replace("Host:", "X-ZRelay-Check: approval" + EOL + "Host:");
            proxy.setDiscoveryResponder((bytes, ip) -> {
                check(LOCAL_IP.equals(ip), "Approval did not use socket peer");
                calls.incrementAndGet();
                return proof.getBytes(StandardCharsets.US_ASCII);
            });
            status(port, auth, 403);
            exhausted = false;
            status(port, auth, 403);
            approved = true;
            try {
                status(port, auth, 200);
                status(port, auth.replace("approval", "anything"), 400);
                status(port, auth.replace("Host:", "X-ZRelay-Check: approval" + EOL + "Host:"), 400);
                status(port, auth.replace(path, "/"), 400);
                status(port, auth.replace(path, "http://test.invalid/").replace(LOCAL_IP + ":" + port, "test.invalid"), 400);
                check(calls.get() == 2, "Denied or malformed request reached signer");
                proxy.setDiscoveryResponder((bytes, ip) -> {
                    exhausted = true;
                    return proof.getBytes(StandardCharsets.US_ASCII);
                });
                status(port, auth, 403);
                exhausted = false;
            } finally {
                approved = false;
            }
            proxy.setDiscoveryResponder((bytes, ip) -> null);
            status(port, request, 503);
            proxy.setDiscoveryResponder((bytes, ip) -> { throw new IOException("Unavailable"); });
            status(port, request, 503);
        } finally {
            proxy.setDiscoveryResponder(null);
            exhausted = false;
        }
        status(port, request, 404);
        check(before == registrations.get() && allowed == checks.get() && dialed == dials.get(),
                "Liveness probe changed client state or reached the upstream");
    }

    private static int testWpad(LocalProxy proxy) throws IOException {
        int port = proxy.port(), before = registrations.get(), allowed = checks.get(), dialed = dials.get();
        String pac = status(port, local(port, "/proxy.pac"), 200);
        String alias = local(port, "/wpad.dat");
        check(pac.equals(status(port, alias, 200)), "Configured port must serve the same PAC");
        check(pac.contains("Content-Type: application/x-ns-proxy-autoconfig" + EOL)
                && pac.contains("Cache-Control: no-store" + EOL), "Unexpected PAC headers");
        status(port, alias.replace(LOCAL_IP, "wpad"), 400);
        status(port, alias.replace("GET ", "POST "), 400);
        check(!proxy.wpadListening(), "WPAD must be opt-in");
        check(proxy.startWpad(port) == -1 && !proxy.wpadListening() && proxy.isListening(),
                "A port conflict broke the proxy");
        int wpad = proxy.startWpad(0);
        check(wpad > 0 && proxy.wpadListening() && wpad == proxy.startWpad(0), "Expected a single WPAD listener");
        String direct = local(wpad, "/wpad.dat");
        String probe = direct.replace(LOCAL_IP + ":" + wpad, "wpad");
        admitLocal = false;
        try (Socket denied = request(wpad, probe)) { closed(denied); }
        finally { admitLocal = true; }
        exhausted = true;
        try { check(pac.equals(status(wpad, probe, 200)), "Local WPAD used the forwarding budget"); }
        finally { exhausted = false; }
        for (String host : new String[]{"wpad", "WpAd.", "WPAD:" + wpad, LOCAL_IP, LOCAL_IP + ":" + wpad})
            check(pac.equals(status(wpad, probe.replace("Host: wpad", "Host: " + host), 200)), "Wrong PAC");
        String headers = pac.substring(0, pac.indexOf(EOL + EOL) + 4);
        check(headers.equals(status(wpad, probe.replace("GET ", "HEAD "), 200)), "WPAD HEAD response");
        for (String host : new String[]{"wpad.invalid", "wpad:" + port, "other.invalid", "127.0.0.2"})
            status(wpad, probe.replace("Host: wpad", "Host: " + host), 400);
        for (String path : new String[]{"/", "/diagnostics", "/status", "/proxy.pac", "/discover/probe",
                "/wpad.dat?x", "http://wpad/wpad.dat", "//wpad/wpad.dat"})
            status(wpad, local(wpad, path), 400);
        status(wpad, probe.replace("GET ", "POST "), 400);
        status(wpad, probe.replace(EOL + EOL, EOL + "Content-Length: 1" + EOL + EOL + "x"), 400);
        status(wpad, "GET /wpad.dat HTTP/1.0" + EOL + EOL, 400);
        approved = true;
        try {
            status(wpad, CONNECT, 400);
            status(wpad, GET + EOL, 400);
        } finally { approved = false; }
        check(before == registrations.get() && allowed == checks.get() && dialed == dials.get(),
                "WPAD must never register clients, trigger admission or dial upstream");
        return wpad;
    }

    private static void testSetup(int port) throws IOException {
        int at = checks.get(), started = registrations.get();
        String endpoint = LOCAL_IP + ":" + port;
        String pac = status(port, local(port, "/proxy.pac"), 200);
        check(pac.contains("Content-Type: application/x-ns-proxy-autoconfig\r\n")
                && pac.contains("function FindProxyForURL(") && pac.contains("PROXY " + endpoint)
                && pac.contains("return 'DIRECT'") && !pac.contains("dnsResolve"), "Bad PAC");
        String head = status(port, local(port, "/proxy.pac").replace("GET ", "HEAD "), 200);
        check(head.endsWith(EOL + EOL), "HEAD has a body");
        check(status(port, local(port, "/status"), 200).endsWith("pending"), "Expected pending");
        status(port, local(port, "/diagnostics"), 403);
        status(port, local(port, "/missing"), 404);
        status(port, local(port, "/proxy.pac").replace("GET ", "POST "), 400);
        status(port, local(port, "/").replace(LOCAL_IP, "other.invalid"), 400);
        status(port, local(port, "/status").replace(LOCAL_IP, "other.invalid"), 400);
        status(port, local(port, "/proxy.pac").replace(LOCAL_IP, "other.invalid"), 400);
        status(port, local(port, "http://other.invalid/"), 400);
        status(port, local(port, "//other.invalid/"), 400);
        status(port, local(port, "/").replace(EOL + EOL, EOL + "Content-Length: 1\r\n\r\nx"), 400);
        check(registrations.get() == started, "A read-only route registered a client");
        String setup = status(port, local(port, "/"), 200);
        check(setup.contains("<html lang=\"en\"") && setup.contains("data-state=\"pending\"")
                && setup.replace("<wbr>", "").contains("http://" + endpoint + "/proxy.pac") && setup.contains("get('/status'")
                && setup.contains("get('/diagnostics'") && setup.contains("href=\"https://example.com/\"")
                && setup.contains("Content-Security-Policy:") && setup.contains("frame-ancestors 'none'")
                && setup.contains("Cache-Control: no-store"), "Invalid setup HTML or security headers");
        check(registrations.get() == started + 1, "Landing page must register the laptop");
        approved = true;
        check(status(port, local(port, "/status"), 200).endsWith("approved"), "Approval not visible");
        check(status(port, local(port, "http://" + endpoint + "/"), 200).contains("data-state=\"approved\""),
                "Proxied setup URL did not reach the phone");
        check(status(port, local(port, "/proxy.pac"), 200).equals(pac), "PAC changed on approval");
        check(status(port, local(port, "/diagnostics"), 200).contains("Requests 0"), "Counted setup");
        check(checks.get() == at, "Portal request reset grant expiration");
        exhausted = true;
        status(port, CONNECT, 403);
        status(port, GET + EOL, 403);
        status(port, local(port, "/diagnostics"), 403);
        check(status(port, local(port, "/status"), 200).endsWith("exhausted"), "Missing budget signal");
        check(status(port, local(port, "/"), 200).contains("data-state=\"exhausted\""), "Missing budget UI");
        exhausted = approved = false;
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

    private static void testBoundaries(int port) throws IOException {
        String start = local(port, "/status").replace(EOL + EOL, EOL + "X-Padding: ");
        for (int size : new int[]{8191, 8192, 8193, 8194, 8195, 16385, 32768, 32769}) {
            String h = start + new String(new char[size - start.length() - 4]).replace('\0', 'a') + EOL + EOL;
            status(port, h, size > 32768 ? 400 : 200);
        }
    }

    private static void testTruncation(int port, ServerSocket upstream) throws IOException {
        remaining = 3;
        String established = "HTTP/1.1 200 Connection Established\r\n\r\n";
        String header = CONNECT.replace(EOL + EOL, EOL + "X-Padding: " +
                new String(new char[10000]).replace('\0', 'a') + EOL + EOL);
        try (Socket c = request(port, header + "abcdef"); Socket u = upstream.accept()) {
            u.setSoTimeout(3500);
            check(established.equals(read(c, established.length())), "Large header blocked CONNECT");
            check("abc".equals(read(u, 8)), "Upload exceeded the data limit or lost buffered TLS bytes");
            check(remaining == 0, "Bytes not reserved");
        }
        remaining = 3;
        try (Socket c = request(port, CONNECT); Socket u = upstream.accept()) {
            u.setSoTimeout(3500);
            check(established.equals(read(c, established.length())), "Missing CONNECT response");
            send(u, "123456");
            check("123".equals(read(c, 10)), "Download exceeded the data limit");
        }
        remaining = -1;
        // A different device exhausts the budget while this tunnel sits idle.
        try (Socket c = request(port, CONNECT); Socket u = upstream.accept()) {
            u.setSoTimeout(3500);
            check(established.equals(read(c, established.length())), "Idle CONNECT not established");
            exhausted = true;
            closed(c);
            closed(u);
            status(port, local(port, "/diagnostics"), 403);
        check(status(port, local(port, "/status"), 200).endsWith("exhausted"), "Status unavailable at limit");
        } finally {
            exhausted = false;
        }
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

    /** Keep every tunnel open through the final exchange. Never dial outside loopback. */
    private static void capacity(Inet4Address addr, LocalProxy.Gate gate, LocalProxy.Dialer dialer,
                                 ServerSocket upstream, int limit) throws Exception {
        int count = limit == 0 ? 128 : limit;
        String ok = "HTTP/1.1 200 Connection Established" + EOL
                + (limit == 0 ? "" : "X-ZRelay-Capacity: " + limit + EOL) + EOL;
        Socket[] clients = new Socket[count], peers = new Socket[count];
        approved = true;
        try (LocalProxy proxy = limit == 0 ? new LocalProxy(addr, 0, gate, dialer, true, true, false, count)
                : new LocalProxy(addr, 0, gate, dialer, true, true, false, limit,
                        null, ConnectDownloads.NONE, true, null, null)) {
            int port = proxy.port();
            for (int i = 0; i < count; i++) {
                clients[i] = request(port, CONNECT);
                String header = readHeader(new DataInputStream(clients[i].getInputStream()));
                check(ok.equals(header), "Wrong capacity for tunnel " + (i + 1) + ": " + header);
                peers[i] = upstream.accept();
                peers[i].setSoTimeout(3500);
            }
            int before = dials.get();
            status(port, CONNECT, 503);
            check(status(port, GET + EOL, 503).contains("Sharing phone\nAll connections are in use.\n\n→ "), "Busy reply");
            check(status(port, local(port, "/status"), 200).endsWith("approved"), "Starved local status");
            status(port, local(port, "/proxy.pac"), 200);
            check(dials.get() == before, "Attempted an upstream connection at capacity");
            for (int i = 0; i < count; ++i) {
                send(clients[i], "up" + i);
                send(peers[i], "down" + i);
            }
            for (int i = 0; i < count; ++i) {
                check(("up" + i).equals(read(peers[i], ("up" + i).length())), "Crossed upload");
                check(("down" + i).equals(read(clients[i], ("down" + i).length())), "Crossed download");
            }
            approved = false;
            proxy.disconnect(LOCAL_IP);
            for (int i = 0; i < count; i++) {
                closed(clients[i]);
                closed(peers[i]);
            }
            status(port, CONNECT, 403);
            approved = true;
            try (Socket next = request(port, CONNECT); Socket remote = upstream.accept()) {
                check(ok.equals(read(next, ok.length())), "No capacity after disconnect");
                remote.setSoTimeout(3500);
                send(next, "renewed");
                check("renewed".equals(read(remote, 7)), "Replacement tunnel not working");
            }
            System.out.println("Capacity PASS: " + count + " live CONNECT tunnels, bidirectional payload, "
                    + "overload, local status, group disconnect and recovery");
        } finally {
            for (Socket s : clients) if (s != null) s.close();
            for (Socket s : peers) if (s != null) s.close();
        }
    }

    private static void extendedPorts(LocalProxy.Gate gate, Inet4Address bind) throws Exception {
        AtomicInteger target = new AtomicInteger();
        try (ServerSocket endpoint = new ServerSocket(0, 4, bind);
             LocalProxy relay = new LocalProxy(bind, 0, gate, (name, port) -> {
                check(name.equals("test.invalid"), "Wrong destination");
                target.set(port);
                return new Socket(bind, endpoint.getLocalPort());
             }, false, true, false, 192, null, ConnectDownloads.NONE, true, null, null)) {
            int port = relay.port();
            endpoint.setSoTimeout(3000);
            approved = false;
            status(port, CONNECT.replace(":443", ":22"), 403);
            approved = true;
            exhausted = true;
            status(port, CONNECT.replace(":443", ":22"), 403);
            exhausted = false;
            status(port, GET + EOL, 403);
            for (String value : new String[]{"0","65536","-1","+22","022","22/path","22?","22#",""}) {
                status(port, CONNECT.replace(":443", ":" + value), 400);
            }
            status(port, CONNECT.replaceFirst(":443", ":22"), 400);
            check(target.get() == 0, "Invalid request dialed upstream");
            String ok = "HTTP/1.1 200 Connection Established" + EOL + "X-ZRelay-Capacity: 192" + EOL + EOL;
            long beforeUp = up.get(), beforeDown = down.get();
            for (int dest : new int[]{1, 22, 80, 443, 3306, 65535}) {
                try (Socket c = request(port, CONNECT.replace(":443", ":" + dest) + "AB");
                     Socket peer = endpoint.accept()) {
                    peer.setSoTimeout(3000);
                    check(target.get() == dest && read(c, ok.length()).equals(ok), "Wrong TCP port " + dest);
                    check(read(peer, 2).equals("AB"), "Did not receive pipelined data");
                    send(peer, "CD");
                    check(read(c, 2).equals("CD"), "Did not receive reply");
                    relay.disconnect(LOCAL_IP);
                    check(peer.getInputStream().read() < 0, "Upstream survived revocation");
                }
            }
            // The peer can read a write before the worker posts its byte count.
            long deadline = System.nanoTime() + 2_000_000_000L;
            while ((up.get() - beforeUp < 12 || down.get() - beforeDown < 12)
                    && System.nanoTime() < deadline) Thread.sleep(2);
            check(up.get() - beforeUp == 12 && down.get() - beforeDown == 12, "Tunnel accounting");
            System.out.println("TCP PASS: 1, 22, 80, 443, 3306, 65535, early bytes, policy, accounting, revocation");
        }
    }

    private static void idleTimer(Inet4Address local, LocalProxy.Gate gate) throws Exception {
        java.lang.reflect.Field field = LocalProxy.class.getDeclaredField("timer");
        field.setAccessible(true);
        java.util.concurrent.ScheduledThreadPoolExecutor timer;
        try (LocalProxy relay = new LocalProxy(local, 0, new SessionMeter(gate, 0),
                (host, port) -> { throw new AssertionError("Unexpected upstream"); })) {
            timer = (java.util.concurrent.ScheduledThreadPoolExecutor)field.get(relay);
            check(timer.getQueue().isEmpty(), "Idle relay scheduled a heartbeat");
            int wpad = relay.startWpad(0);
            try (Socket regular = request(relay.port(), "GET ")) {
                for (int n = 0; n < 200 && timer.getQueue().isEmpty(); n++) Thread.sleep(5);
                check(timer.getQueue().size() == 1, "Missing header alarm");
                try (Socket early = request(wpad, "GET ")) {
                    early.setSoTimeout(6000);
                    closed(early);
                }
                for (int n = 0; n < 200 && timer.getCompletedTaskCount() == 0; n++) Thread.sleep(5);
                check(timer.getCompletedTaskCount() == 1 && timer.getQueue().size() == 1,
                        "WPAD did not replace and rearm the header alarm");
                send(regular, local(relay.port(), "/status").substring(4));
                check(read(regular, 12).equals("HTTP/1.1 200"), "Regular header expired with WPAD");
                for (int n = 0; n < 200 && !timer.getQueue().isEmpty(); n++) Thread.sleep(5);
                check(timer.getQueue().isEmpty(), "Last socket did not disarm the timer");
            }
        }
        check(timer.isShutdown() && timer.getQueue().isEmpty(), "Timer survived shutdown");
    }

    public static void main(String[] args) throws Exception {
        Inet4Address local = (Inet4Address)InetAddress.getByName(LOCAL_IP);
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            @Override public boolean local(String ip) { return admitLocal && LOCAL_IP.equals(ip); }
            @Override public LocalProxy.State status(String ip, boolean register) {
                if (register) registrations.incrementAndGet();
                return approved ? LocalProxy.State.APPROVED : LocalProxy.State.PENDING;
            }
            @Override public boolean allowed(String ip) { checks.incrementAndGet(); return approved && local(ip); }
            @Override public boolean full(String ip) { return active(ip); }
            @Override public boolean exhausted() { return exhausted || remaining == 0; }
            @Override public synchronized int reserve(int n) {
                if (remaining < 0) return n;
                int grant = Math.min(n, remaining);
                remaining -= grant;
                return grant;
            }
            @Override public void bytes(String ip, long out, long in) {
                up.addAndGet(out);
                down.addAndGet(in);
            }
        };
        idleTimer(local, gate);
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
            try {
                new LocalProxy(local, 0, gate, dialer, false, false).close();
                throw new AssertionError("No enabled protocol");
            } catch (IllegalArgumentException expected) { }
            approved = true;
            for (boolean http : new boolean[]{false,true}) {
                try (LocalProxy proxy = new LocalProxy(local, 0, gate, dialer, http, !http, true)) {
                    int p = proxy.port();
                    String pac = status(p, local(p, "/proxy.pac"), 200);
                    check(pac.contains("scheme === '" + (http ? "https" : "http") + "') return 'PROXY "
                            + LOCAL_IP + ":" + p + "'; // Disabled.") && !pac.contains("; DIRECT"),
                            "PAC must direct disabled web protocols to local rejection");
                    check(status(p, local(p, "/"), 200).contains("<html lang=\"ko\""), "Language mismatch");
                    check(status(p, local(p, "/diagnostics"), 200).contains("요청 0"), "Diagnostic language");
                    check(status(p, local(p, "/"), 200).contains("href=\"https://example.com/\"") == !http, "HTTPS link state");
                    check(status(p, http ? CONNECT : GET + EOL, 403).endsWith("zRelay\n\n공유하는 휴대폰\n공유하는 휴대폰에서 "
                            + (http ? "HTTPS" : "HTTP") + "가 꺼져 있어요.\n\n→ 그 휴대폰의 zRelay 설정에서 켜고 다시 공유하세요.\n"),
                            "Missing translated error");
                }
            }
            approved = false;
            Socket stalled, wpadStalled;
            int wpad;
            try (LocalProxy proxy = new LocalProxy(local, 0, gate, dialer)) {
                port = proxy.port();
                String setup = "GET / HTTP/1.1\r\nHost: " + LOCAL_IP + ":" + port + "\r\n\r\n";
                testDiscovery(proxy);
                wpad = testWpad(proxy);
                testSetup(port);
                testBoundaries(port);
                check(status(port, CONNECT.replace("CONNECT", "ZUDP").replace(":443",":53"), 403)
                        .endsWith("zRelay\n\nThis protocol is disabled on the phone.\n"), "Connect reply changed");
                status(port, "ZMUX /mux HTTP/1.1\r\nHost: " + LOCAL_IP + ":" + port + EOL + EOL, 403);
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
                testTruncation(port, upstream);
                stalled = request(port, "GET ");
                wpadStalled = request(wpad, "GET ");
                status(port, setup, 200);
            }
            try { closed(stalled); } finally { stalled.close(); }
            try { closed(wpadStalled); } finally { wpadStalled.close(); }
            try {
                request(wpad, "").close();
                throw new AssertionError("WPAD remained open after close()");
            } catch (IOException expected) { }
            try {
                request(port, "").close();
                throw new AssertionError("Server remained open after close()");
            } catch (IOException expected) { }
            for (int invalid : new int[]{LocalProxy.MIN_SESSIONS - 1, LocalProxy.MAX_SESSIONS + 1}) {
                try {
                    new LocalProxy(local, 0, gate, dialer, true, true, false, invalid).close();
                    throw new AssertionError("Invalid session count accepted");
                } catch (IllegalArgumentException expected) { }
            }
            approved = true;
            try (LocalProxy probe = new LocalProxy(local, 0, gate, (h, dst) -> {
                if (h.equals("dns.invalid")) throw new java.net.UnknownHostException();
                if (h.equals("private.invalid")) throw new LocalProxy.DialFailure(LocalProxy.Problem.ADDRESS);
                throw new LocalProxy.DialFailure(LocalProxy.Problem.OFFLINE);
            })) {
                int p = probe.port();
                for (String name : new String[]{"dns.invalid", "private.invalid", "offline.invalid"})
                    status(p, CONNECT.replace("test.invalid",name), 502);
                String numbers = status(p, local(p, "/diagnostics"), 200);
                check(numbers.contains("Requests 3") && numbers.contains("DNS 1") && numbers.contains("Address 1")
                        && numbers.contains("Offline 1") && !numbers.contains(".invalid"), "Diagnostic isolation");
                check(probe.diagnostics("127.0.0.2").contains("Requests 0"), "Counts leaked to a different IP");
                approved = false;
                probe.disconnect(LOCAL_IP);
                status(p, local(p, "/diagnostics"), 403);
                approved = true;
                check(status(p, local(p, "/diagnostics"), 200).contains("Requests 0"), "Stale counts");
            }
            check(LocalProxy.DEFAULT_SESSIONS > 48, "Default session limit regressed");
            capacity(local, gate, dialer, upstream, LocalProxy.MIN_SESSIONS);
            capacity(local, gate, dialer, upstream, 0);
            extendedPorts(gate, local);
        }
        System.out.println("LocalProxyTest PASS: discovery, portal, PAC, WPAD, languages, protocols, quota, approvals, HTTP, CONNECT, usage and shutdown");
    }
}
