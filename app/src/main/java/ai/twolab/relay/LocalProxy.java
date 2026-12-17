package ai.twolab.relay;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.Closeable;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.Inet4Address;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.URI;
import java.net.URISyntaxException;
import java.nio.charset.StandardCharsets;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.SynchronousQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.regex.Pattern;

/** A single Wi-Fi session. Each client connection carries one HTTP request or one TLS tunnel. */
public final class LocalProxy implements Closeable {
    public interface Gate {
        boolean allowed(String ip);
        void bytes(String ip, long up, long down);
    }

    /** Resolve on the selected upstream network. Reject all nonpublic destinations before dialing. */
    public interface Dialer {
        Socket connect(String host, int port) throws IOException;
    }

    private static final int MAX_SESSIONS = 48;
    private static final int MAX_HEADER = 32768;
    private static final int HEADER_SECONDS = 15;
    private static final int IDLE_SECONDS = 180;
    private static final Pattern TOKEN = Pattern.compile("[!#$%&'*+.^_`|~0-9A-Za-z-]+");
    private static final Pattern METHODS = Pattern.compile("GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS");
    private static final byte[] ESTABLISHED = latin("HTTP/1.1 200 Connection Established\r\n\r\n");

    private final Gate gate;
    private final Dialer dialer;
    private final ServerSocket server;
    private final String localAuthority;
    private final Set<Session> sessions = ConcurrentHashMap.newKeySet();
    private final ThreadPoolExecutor workers = pool("zRelay-client");
    private final ThreadPoolExecutor uploads = pool("zRelay-up");
    private final ScheduledExecutorService timer =
            Executors.newSingleThreadScheduledExecutor(r -> thread(r, "zRelay-timer"));

    public LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer) throws IOException {
        if (bind == null || bind.isAnyLocalAddress() || bind.isMulticastAddress()
                || "255.255.255.255".equals(bind.getHostAddress()) || gate == null || dialer == null) {
            throw new IllegalArgumentException("A unicast bind address and both callbacks are required");
        }
        this.gate = gate;
        this.dialer = dialer;
        server = new ServerSocket();
        try {
            server.bind(new InetSocketAddress(bind, port), MAX_SESSIONS);
            localAuthority = bind.getHostAddress() + ":" + server.getLocalPort();
            timer.scheduleAtFixedRate(() -> {
                long now = System.nanoTime();
                for (Session s : sessions) if (now - s.deadline >= 0) s.close();
            }, 1, 1, TimeUnit.SECONDS);
            thread(this::accept, "zRelay-listener").start();
        } catch (IOException | RuntimeException e) {
            close();
            throw e;
        }
    }

    private static Thread thread(Runnable job, String name) {
        Thread t = new Thread(job, name);
        t.setDaemon(true);
        return t;
    }

    private static ThreadPoolExecutor pool(String name) {
        return new ThreadPoolExecutor(0, MAX_SESSIONS, 30, TimeUnit.SECONDS,
                new SynchronousQueue<>(), r -> thread(r, name));
    }

    public int port() { return server.getLocalPort(); }

    private void accept() {
        try {
            while (!server.isClosed()) {
                Session s = new Session(server.accept());
                sessions.add(s);
                if (server.isClosed()) s.close();
                else try {
                    workers.execute(s);
                } catch (RejectedExecutionException busy) {
                    s.close();
                }
            }
        } catch (IOException failed) {
            close();
        }
    }

    /** The caller revokes permission in Gate first, then closes that peer's active sockets. */
    public void disconnect(String ip) {
        for (Session s : sessions) if (s.ip.equals(ip)) s.close();
    }

    @Override public void close() {
        quietly(server);
        for (Session s : sessions) s.close();
        workers.shutdownNow();
        uploads.shutdownNow();
        timer.shutdownNow();
    }

    private static void quietly(Closeable c) {
        if (c != null) try { c.close(); } catch (IOException ignored) { }
    }

    private final class Session implements Runnable, Closeable {
        final Socket client;
        final String ip;
        volatile Socket remote;
        volatile long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(HEADER_SECONDS);
        boolean committed;

        Session(Socket client) {
            this.client = client;
            ip = client.getInetAddress().getHostAddress();
        }

        void touch() { deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(IDLE_SECONDS); }

        @Override public void close() {
            quietly(client);
            quietly(remote);
            sessions.remove(this);
        }

        @Override public void run() {
            try {
                boolean permitted = gate.allowed(ip);
                InputStream in = new BufferedInputStream(client.getInputStream());
                String head = readHeader(in);
                if (!permitted || !gate.allowed(ip)) {
                    reply("403 Forbidden", "이 노트북의 주소는 " + ip + "입니다.\n\n"
                            + "휴대전화의 zRelay에서 이 주소와 일치하는 기기만 승인하고 이 페이지를 새로고침하세요.");
                    return;
                }
                Request req = parse(head, localAuthority);
                if (req.local) {
                    reply("200 OK", "기기 " + ip + " 승인 완료\n\n"
                            + "HTTP와 HTTPS 프록시에 아래 값을 입력하세요.\n"
                            + "서버    " + server.getInetAddress().getHostAddress() + "\n포트    " + port()
                            + "\n\n사용 후 기존 프록시 설정으로 되돌리세요.");
                    return;
                }
                if (client.isClosed() || !gate.allowed(ip)) return;
                touch();
                remote = dialer.connect(req.host, req.tunnel ? 443 : 80);
                // Revocation can race DNS and connect. No traffic may survive that race.
                if (client.isClosed() || !gate.allowed(ip)) return;
                OutputStream out = remote.getOutputStream();
                OutputStream back = client.getOutputStream();
                if (req.tunnel) {
                    committed = true;
                    back.write(ESTABLISHED);
                    uploads.execute(() -> {
                        try {
                            pump(in, out, true, -1);
                            remote.shutdownOutput();
                        } catch (IOException | RuntimeException failed) {
                            close();
                        }
                    });
                } else {
                    out.write(req.header);
                    gate.bytes(ip, req.header.length, 0);
                    pump(in, out, true, req.length);
                }
                pump(remote.getInputStream(), back, false, -1);
                if (!committed) reply("502 Bad Gateway", "서버에서 응답이 없습니다.");
            } catch (BadRequest invalid) {
                reply("400 Bad Request", "HTTP 80, HTTPS 443 웹 요청만 지원합니다.");
            } catch (IOException | RuntimeException failed) {
                if (!committed) reply("502 Bad Gateway", "연결할 수 없습니다. 주소와 모바일 데이터를 확인하세요.");
            } finally {
                close();
            }
        }

        private void pump(InputStream in, OutputStream out, boolean up, long remaining) throws IOException {
            byte[] buffer = new byte[32768];
            while (remaining != 0) {
                int n = in.read(buffer, 0, remaining < 0 ? buffer.length : (int)Math.min(remaining, buffer.length));
                if (n < 0) {
                    if (remaining > 0) throw new EOFException();
                    break;
                }
                if (!up) committed = true;
                out.write(buffer, 0, n);
                touch();
                gate.bytes(ip, up ? n : 0, up ? 0 : n);
                if (remaining > 0) remaining -= n;
            }
        }

        private void reply(String status, String message) {
            if (committed || client.isClosed()) return;
            committed = true;
            byte[] content = ("zRelay\n\n" + message + "\n").getBytes(StandardCharsets.UTF_8);
            try {
                OutputStream out = client.getOutputStream();
                out.write(latin("HTTP/1.1 " + status + "\r\nConnection: close\r\nCache-Control: no-store\r\n"
                        + "Content-Type: text/plain; charset=utf-8\r\nContent-Length: " + content.length + "\r\n\r\n"));
                out.write(content);
            } catch (IOException ignored) { }
        }
    }

    private static byte[] latin(String text) { return text.getBytes(StandardCharsets.ISO_8859_1); }

    private static final class BadRequest extends Exception {
        private static final long serialVersionUID = 1L;
    }

    private static final class Request {
        boolean local, tunnel;
        String host;
        byte[] header;
        long length;
    }

    /** Preserve bytes after CRLF CRLF: CONNECT clients may already have sent TLS data. */
    private static String readHeader(InputStream in) throws IOException, BadRequest {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        int last = 0;
        while (bytes.size() < MAX_HEADER) {
            int ch = in.read();
            if (ch < 0) throw new EOFException();
            if (ch == 127 || (ch < 32 && ch != 13 && ch != 10 && ch != 9)) throw new BadRequest();
            bytes.write(ch);
            last = (last << 8) | ch;
            if (last == 0x0d0a0d0a) return bytes.toString("ISO-8859-1");
        }
        throw new BadRequest();
    }

    private static Request parse(String head, String localAuthority) throws BadRequest {
        String[] lines = head.split("\r\n");
        if (lines.length == 0 || lines.length > 101) throw new BadRequest();
        for (String line : lines) if (line.indexOf('\r') >= 0 || line.indexOf('\n') >= 0) throw new BadRequest();
        String[] line = lines[0].split(" ", -1);
        if (line.length != 3 || !(line[2].equals("HTTP/1.1") || line[2].equals("HTTP/1.0"))
                || !line[1].matches("[!-~]+")) throw new BadRequest();
        Request req = new Request();
        req.tunnel = line[0].equals("CONNECT");
        if (!req.tunnel && !METHODS.matcher(line[0]).matches()) throw new BadRequest();

        String hostField = null;
        boolean lengthSeen = false;
        String[] names = new String[lines.length];
        Set<String> remove = new HashSet<>();
        for (int i = 1; i < lines.length; ++i) {
            int colon = lines[i].indexOf(':');
            if (colon < 1) throw new BadRequest();
            String name = lines[i].substring(0, colon).toLowerCase(Locale.ROOT);
            if (!TOKEN.matcher(name).matches()) throw new BadRequest();
            names[i] = name;
            String value = lines[i].substring(colon + 1).trim();
            switch (name) {
                case "host":
                    if (hostField != null || value.isEmpty()) throw new BadRequest();
                    hostField = value;
                    break;
                case "content-length":
                    if (lengthSeen || !value.matches("[0-9]{1,19}")) throw new BadRequest();
                    try { req.length = Long.parseLong(value); }
                    catch (NumberFormatException e) { throw new BadRequest(); }
                    lengthSeen = true;
                    break;
                case "transfer-encoding": case "expect": case "upgrade": case "trailer":
                    throw new BadRequest();
                case "connection": case "proxy-connection":
                    for (String part : value.split(",", -1)) {
                        String field = part.trim().toLowerCase(Locale.ROOT);
                        if (!TOKEN.matcher(field).matches() || field.equals("host") || field.equals("content-length"))
                            throw new BadRequest();
                        remove.add(field);
                    }
                    break;
                default: break;
            }
        }
        if (hostField == null && "HTTP/1.1".equals(line[2])) throw new BadRequest();
        if ("GET".equals(line[0]) && localAuthority.equals(hostField)
                && (line[1].equals("/") || line[1].equals("http://" + localAuthority + "/"))) {
            req.local = true;
            return req;
        }

        URI uri;
        try { uri = new URI(req.tunnel ? "https://" + line[1] : line[1]); }
        catch (URISyntaxException e) { throw new BadRequest(); }
        if (uri.getHost() == null || uri.getRawUserInfo() != null || uri.getRawFragment() != null
                || uri.getRawAuthority().endsWith(":")) throw new BadRequest();
        String host = uri.getHost();
        int port = req.tunnel ? 443 : 80;
        if (hostField != null && !host.equalsIgnoreCase(hostField)
                && !(host + ":" + port).equalsIgnoreCase(hostField)) throw new BadRequest();
        req.host = host.startsWith("[") ? host.substring(1, host.length()-1) : host;
        if (req.host.indexOf('%') >= 0) throw new BadRequest();
        if (req.tunnel) {
            if (req.length != 0 || uri.getPort() != port || !(host + ":443").equalsIgnoreCase(line[1]))
                throw new BadRequest();
            return req;
        }
        if (!"http".equalsIgnoreCase(uri.getScheme()) || (uri.getPort() != -1 && uri.getPort() != port))
            throw new BadRequest();
        String path = uri.getRawPath();
        if (path.isEmpty()) path = "/";
        if (uri.getRawQuery() != null) path += "?" + uri.getRawQuery();
        StringBuilder forward = new StringBuilder(line[0]).append(' ').append(path)
                .append(" HTTP/1.1\r\nHost: ").append(host).append("\r\nConnection: close\r\n");
        if (lengthSeen) forward.append("Content-Length: ").append(req.length).append("\r\n");
        for (int i = 1; i < lines.length; ++i) {
            String n = names[i];
            if (remove.contains(n) || n.equals("connection") || n.equals("host") || n.equals("te")
                    || n.equals("keep-alive") || n.equals("content-length") || n.startsWith("proxy-")
                    || n.equals("forwarded") || n.startsWith("x-forwarded-") || n.equals("x-real-ip")) continue;
            forward.append(lines[i]).append("\r\n");
        }
        req.header = latin(forward.append("\r\n").toString());
        return req;
    }
}
