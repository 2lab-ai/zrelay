package ai.twolab.relay;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.FileNotFoundException;
import java.io.IOException;
import java.io.InputStream;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.Base64;
import java.util.HashMap;
import java.util.Map;

import static ai.twolab.relay.LocalProxy.State;

/** Exercise the actual localhost HTTP handler, including interrupted and unauthorized transfers. */
public final class ConnectDownloadsTest {
    private static final String ZIP = "/connect/zRelay-Connect-macos-arm64.zip";
    private static final String HASH = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

    private static final class Gate implements LocalProxy.Gate {
        volatile State state = State.APPROVED;
        volatile int registrations, upstream;
        public boolean local(String ip) { return "127.0.0.1".equals(ip); }
        public State status(String ip, boolean register) {
            if (register) registrations++;
            return state;
        }
        public boolean allowed(String ip) { upstream++; return false; }
        public int reserve(int n) { upstream++; return n; }
        public void bytes(String ip, long sent, long received) { upstream++; }
    }

    private static final class Assets implements ConnectDownloads.Source {
        final Map<String, byte[]> files = new HashMap<>();
        volatile int opens;
        volatile Gate revoke;
        void add(String name) {
            byte[] payload = new byte[159743];
            for (int i = 0; i < payload.length; i++) payload[i] = (byte)(i + name.hashCode());
            files.put("connect/" + name, payload);
            files.put("connect/" + name + ".sha256", (HASH + "  " + name + "\n").getBytes(StandardCharsets.US_ASCII));
        }
        public long length(String key) throws IOException {
            if (!files.containsKey(key)) throw new FileNotFoundException();
            return files.get(key).length;
        }
        public InputStream open(String key) throws IOException {
            opens++;
            if (!files.containsKey(key)) throw new FileNotFoundException();
            return new ByteArrayInputStream(files.get(key)) {
                @Override public int read(byte[] data, int offset, int size) {
                    if (pos > 0 && revoke != null) revoke.state = State.BLOCKED;
                    return super.read(data, offset, size);
                }
            };
        }
    }

    private static LocalProxy start(Gate gate, ConnectDownloads downloads) throws IOException {
        return new LocalProxy((Inet4Address)InetAddress.getByName("127.0.0.1"), 0, gate,
                (host, port) -> { gate.upstream++; throw new IOException(); },
                false, true, false, LocalProxy.MIN_SESSIONS, null, downloads);
    }

    private static String request(LocalProxy server, String method, String path, int code) throws IOException {
        try (Socket socket = new Socket("127.0.0.1", server.port())) {
            socket.setSoTimeout(3000);
            String query = method + " " + path + " HTTP/1.1\r\nHost: 127.0.0.1:" + server.port() + "\r\n\r\n";
            socket.getOutputStream().write(query.getBytes(StandardCharsets.US_ASCII));
            ByteArrayOutputStream bytes = new ByteArrayOutputStream();
            byte[] buffer = new byte[8192];
            InputStream in = socket.getInputStream();
            for (int n; (n = in.read(buffer)) != -1;) bytes.write(buffer, 0, n);
            String response = bytes.toString("ISO-8859-1");
            assert response.startsWith("HTTP/1.1 " + code + " ") : method + " " + path;
            return response;
        }
    }

    private static byte[] body(String response) {
        return response.substring(response.indexOf("\r\n\r\n") + 4).getBytes(StandardCharsets.ISO_8859_1);
    }

    private static void checkPage(ConnectDownloads catalog, boolean ko) throws Exception {
        RelayPage page = new RelayPage("192.168.49.1", 8787, true, true, ko, catalog);
        String html = page.html("192.168.49.2", State.APPROVED);
        assert html.contains(ko ? "zRelay Connect 다운로드" : "Download zRelay Connect");
        assert html.contains(ko ? "프록시 자동 검색" : "Auto proxy discovery");
        assert html.contains("navigator.userAgent") && html.contains("files.prepend(match)");
        assert html.contains("Apple") && html.contains("Intel") && html.contains("ARM64");
        String script = html.substring(html.indexOf("<script>") + 8, html.indexOf("</script>"));
        byte[] hash = MessageDigest.getInstance("SHA-256").digest(script.getBytes(StandardCharsets.UTF_8));
        assert page.csp().contains("'sha256-" + Base64.getEncoder().encodeToString(hash) + "'");
        for (String os : new String[]{"macos", "windows", "linux"}) {
            assert html.contains("data-os=\"" + os + "\"");
            for (String cpu : new String[]{"arm64", "amd64"}) {
                String href = "href=\"/connect/zRelay-Connect-" + os + "-" + cpu + ".zip";
                assert html.contains(href + "\"") && html.contains(href + ".sha256\"");
            }
        }
    }

    public static void main(String[] args) throws Exception {
        Gate gate = new Gate();
        Assets assets = new Assets();
        try (LocalProxy server = start(gate, new ConnectDownloads(assets))) {
            assert !request(server, "GET", "/", 200).contains("/connect/");
            request(server, "GET", ZIP, 404);
        }
        assets.add("zRelay-Connect-macos-arm64.zip");
        assets.add("zRelay-Connect-linux-amd64.zip");
        assets.files.put("connect/zRelay-Connect-linux-amd64.zip.sha256", new byte[8]);
        ConnectDownloads partial = new ConnectDownloads(assets);
        assert partial.available() && partial.find(ZIP) != null && partial.archive("linux", "amd64") == null;
        for (String os : new String[]{"macos", "windows", "linux"})
            for (String cpu : new String[]{"arm64", "amd64"}) assets.add("zRelay-Connect-" + os + "-" + cpu + ".zip");
        ConnectDownloads catalog = new ConnectDownloads(assets);
        checkPage(catalog, false);
        checkPage(catalog, true);
        try (LocalProxy server = start(gate, catalog)) {
            int opens = assets.opens;
            for (State state : State.values()) if (state != State.APPROVED) {
                gate.state = state;
                request(server, "GET", ZIP, 403);
                request(server, "HEAD", ZIP + ".sha256", 403);
            }
            gate.state = State.APPROVED;
            for (String path : new String[]{"/connect/", ZIP + "?q", ZIP + "#", ZIP + "/..",
                    "/connect/../AndroidManifest.xml", "/connect/%2e%2e/x", ZIP + ".exe", ZIP + "%00"})
                request(server, "GET", path, 404);
            request(server, "POST", ZIP, 400);
            assert assets.opens == opens && gate.registrations == 1;
            String page = request(server, "GET", "/", 200);
            for (Map.Entry<String, byte[]> file : assets.files.entrySet()) {
                String path = "/" + file.getKey();
                assert page.contains("href=\"" + path + "\"");
                int before = assets.opens;
                String head = request(server, "HEAD", path, 200);
                assert body(head).length == 0 && assets.opens == before;
                assert head.contains("Content-Length: " + file.getValue().length + "\r\n");
                assert head.contains("Content-Disposition: attachment; filename=\"" + path.substring(9) + "\"");
                assert head.contains("X-Content-Type-Options: nosniff");
                assert head.contains(path.endsWith(".zip") ? "application/zip" : "text/plain");
                assert Arrays.equals(body(request(server, "GET", path, 200)), file.getValue());
            }
            assets.revoke = gate;
            byte[] interrupted = body(request(server, "GET", ZIP, 200));
            assert interrupted.length == 65536 && gate.state == State.BLOCKED;
            request(server, "GET", ZIP, 403);
            assert gate.upstream == 0 && gate.registrations == 2;
        }
        System.out.println("ConnectDownloads PASS: platform links, CSP, offline ZIPs, hashes, HEAD, approval and revocation");
    }
}
