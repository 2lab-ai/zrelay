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
        String oversized;
        volatile int opens, scans;
        volatile Gate revoke;
        void add(String name) {
            byte[] payload = new byte[159743];
            for (int i = 0; i < payload.length; i++) payload[i] = (byte)(i + name.hashCode());
            files.put("connect/" + name, payload);
            files.put("connect/" + name + ".sha256", (HASH + "  " + name + "\n").getBytes(StandardCharsets.US_ASCII));
        }
        public long length(String key) throws IOException {
            if (!files.containsKey(key)) throw new FileNotFoundException();
            if (key.equals(oversized)) return 32L * 1024 * 1024 + 1;
            if (key.endsWith("windows-arm64.zip")) throw new FileNotFoundException("Compressed asset");
            if (key.endsWith("macos-amd64.zip")) return -1;
            return files.get(key).length;
        }
        public InputStream open(String key) throws IOException {
            opens++;
            if (!files.containsKey(key)) throw new FileNotFoundException();
            if (key.endsWith(".zip")) scans++;
            return new ByteArrayInputStream(files.get(key)) {
                @Override public int available() { return 0; }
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

    /** A refused download names the reason and leads back to the page that shows the current state. */
    private static void refusals(ConnectDownloads catalog) throws Exception {
        for (boolean ko : new boolean[]{false, true}) {
            Gate gate = new Gate();
            try (LocalProxy server = new LocalProxy((Inet4Address)InetAddress.getByName("127.0.0.1"), 0, gate,
                    (host, port) -> { throw new AssertionError(); }, true, true, ko, LocalProxy.MIN_SESSIONS, null, catalog)) {
                String home = "http://127.0.0.1:" + server.port() + "/\n";
                gate.state = State.PENDING;
                String denied = new String(body(request(server, "GET", ZIP, 403)), StandardCharsets.UTF_8);
                assert denied.startsWith("zRelay\n\n" + (ko ? "다운로드\n" : "Download\n")) && denied.endsWith(home)
                        && denied.split("\n").length == 6 && denied.split("\n")[5].startsWith("→ ") : denied;
                gate.state = State.APPROVED;
                String missing = new String(body(request(server, "GET", "/none", 404)), StandardCharsets.UTF_8);
                assert missing.contains(ko ? "페이지가 없어요" : "no page at this address") && missing.endsWith("→ " + home) : missing;
                assert body(request(server, "HEAD", "/none", 404)).length == 0;
                java.lang.reflect.Field slots = LocalProxy.class.getDeclaredField("downloadSlots");
                slots.setAccessible(true);
                java.util.concurrent.Semaphore busy = (java.util.concurrent.Semaphore)slots.get(server);
                int free = busy.drainPermits();
                String full = new String(body(request(server, "GET", ZIP, 503)), StandardCharsets.UTF_8);
                assert free == 4 && full.contains(ko ? "다른 다운로드가 진행 중" : "Other downloads are running")
                        && full.contains(ko ? "→ 잠시 후 다시 시도" : "→ Wait a moment, then retry") : full;
                busy.release(free);
                request(server, "GET", ZIP, 200);
            }
        }
    }

    static ConnectDownloads fullCatalog() { return fullCatalog(new Assets()); }

    private static ConnectDownloads fullCatalog(Assets assets) {
        for (String os : new String[]{"macos", "windows", "linux"})
            for (String cpu : new String[]{"arm64", "amd64"}) assets.add("zRelay-Connect-" + os + "-" + cpu + ".zip");
        return new ConnectDownloads(assets);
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
        RelayPage page = new RelayPage("192.168.49.1", 8787, true, true, ko, catalog, true);
        String html = page.html("192.168.49.2", State.APPROVED, false);
        String webOnly = new RelayPage("192.168.49.1", 8787, true, true, ko, catalog, false)
                .html("192.168.49.2", State.APPROVED, false);
        String script = html.substring(html.indexOf("<script>") + 8, html.indexOf("</script>"));
        byte[] hash = MessageDigest.getInstance("SHA-256").digest(script.getBytes(StandardCharsets.UTF_8));
        assert page.csp().contains("'sha256-" + Base64.getEncoder().encodeToString(hash) + "'");
        assert HASH.equals(catalog.archive("macos", "arm64").sha256);
        // The app opens no window on a Mac. Every other step is in the app itself.
        assert html.contains(ko ? "메뉴 막대" : "menu bar") && !webOnly.contains(ko ? "메뉴 막대" : "menu bar");
        assert webOnly.contains(ko ? "<b>노트북의 모든 앱</b>" : "<b>All apps on laptops</b>") && !html.contains(ko ? "<b>노트북의 모든 앱</b>" : "<b>All apps on laptops</b>");
        for (String each : new String[]{html, webOnly}) {
            assert each.contains(ko ? "zRelay Connect 다운로드" : "Download zRelay Connect");
            assert each.contains(ko ? "Connect 다운로드 검증" : "Verify Connect download");
            for (String os : new String[]{"macos", "windows", "linux"}) {
                // The page offers the first file that carries the name of the system.
                assert each.indexOf("<li data-os=\"" + os + "\"><a download href=\"/connect/zRelay-Connect-" + os
                        + (os.equals("macos") ? "-arm64" : "-amd64")) == each.indexOf("<li data-os=\"" + os) : os;
                for (String cpu : new String[]{"arm64", "amd64"}) {
                    String href = "href=\"/connect/zRelay-Connect-" + os + "-" + cpu + ".zip";
                    assert each.contains(href + "\"") && each.contains(href + ".sha256\"");
                }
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
        assets.add("zRelay-Connect-windows-amd64.zip");
        assets.files.remove("connect/zRelay-Connect-windows-amd64.zip");
        assets.add("zRelay-Connect-linux-arm64.zip");
        assets.oversized = "connect/zRelay-Connect-linux-arm64.zip";
        ConnectDownloads partial = new ConnectDownloads(assets);
        assert partial.available() && partial.find(ZIP) != null && partial.archive("linux", "amd64") == null;
        assert partial.archive("windows", "amd64") == null && assets.scans == 0;
        assert partial.archive("linux", "arm64") == null;
        // A system without a file has its browser steps on the page, and the script must not take them for a download.
        String some = new RelayPage("192.168.49.1", 8787, true, true, false, partial, true).html("192.168.49.2", State.APPROVED, false);
        assert some.contains("<li data-os=\"macos\">") && !some.contains("<li data-os=\"windows\">") && some.contains("<p data-os=\"windows\">");
        assert some.contains("more.querySelector((own ? 'li' : '') + '[data-os=' + os + ']')");
        assets.oversized = null;
        ConnectDownloads catalog = fullCatalog(assets);
        assert assets.scans == 2 : "Only assets without a usable descriptor need a length scan";
        checkPage(catalog, false);
        checkPage(catalog, true);
        refusals(catalog);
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
        System.out.println("ConnectDownloads PASS: platform links, CSP, stored and compressed ZIPs, hashes, HEAD, approval, refusal texts and revocation");
    }
}
