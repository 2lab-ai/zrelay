package ai.twolab.relay;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.Arrays;
import java.util.Random;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;
import javax.net.ssl.SSLServerSocketFactory;

/** Exercise the real CONNECT and TLS wire paths. All clients and upstreams use loopback. */
public final class HttpsFixture {
    private static final byte[] PAYLOAD = new byte[131073];

    private static void serve(ServerSocket origin, boolean reset) throws IOException {
        try (Socket peer = origin.accept()) {
            peer.setSoTimeout(5000);
            if (reset) {
                // Abort after CONNECT succeeded and curl began the TLS handshake.
                if (peer.getInputStream().read() != 22) throw new IOException("Expected TLS handshake");
                peer.setSoLinger(true, 0);
                return;
            }
            BufferedReader in = new BufferedReader(new InputStreamReader(peer.getInputStream(),
                    StandardCharsets.US_ASCII));
            if (!"GET /fixture HTTP/1.1".equals(in.readLine())) throw new IOException("Wrong request");
            String line;
            while ((line = in.readLine()) != null && !line.isEmpty()) { }
            if (line == null) throw new IOException("Short request");
            OutputStream out = peer.getOutputStream();
            out.write(("HTTP/1.1 200 OK\r\nContent-Length: " + PAYLOAD.length
                    + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
            out.write(PAYLOAD);
            out.flush();
        }
    }

    private static void check(int port, ServerSocket origin, String host, String expected)
            throws Exception {
        FutureTask<Void> serving = new FutureTask<>(() -> {
            serve(origin, host.equals("reset.invalid"));
            return null;
        });
        if (origin != null) new Thread(serving, "local-test-origin").start();
        Files.deleteIfExists(Paths.get("body"));
        Process curl = new ProcessBuilder("curl", "-q", "--noproxy", "", "--proxy",
                "http://127.0.0.1:" + port, "--http1.1", "--cacert", "root.pem",
                "--silent", "--show-error", "--max-time", "8", "--output", "body",
                "--write-out", "%{http_connect}/%{http_code}", "https://" + host + "/fixture")
                .redirectError(Paths.get("curl-error").toFile())
                .redirectOutput(Paths.get("codes").toFile()).start();
        if (!curl.waitFor(12, TimeUnit.SECONDS)) {
            curl.destroyForcibly();
            throw new AssertionError("curl timeout");
        }
        if (origin != null) serving.get(6, TimeUnit.SECONDS);
        String codes = new String(Files.readAllBytes(Paths.get("codes")), StandardCharsets.US_ASCII);
        boolean success = "200/200".equals(expected);
        if (!expected.equals(codes) || (curl.exitValue() == 0) != success || curl.exitValue() == 28)
            throw new AssertionError(host + " " + codes + " " + Files.readAllLines(Paths.get("curl-error")));
        if (success && !Arrays.equals(PAYLOAD, Files.readAllBytes(Paths.get("body"))))
            throw new AssertionError("Incorrect TLS response body");
        System.out.println(host + " CONNECT/HTTP " + codes);
    }

    public static void main(String[] args) throws Exception {
        new Random(42).nextBytes(PAYLOAD);
        Inet4Address loop = (Inet4Address) InetAddress.getByAddress(new byte[]{127, 0, 0, 1});
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            public boolean local(String ip) { return "127.0.0.1".equals(ip); }
            public boolean allowed(String ip) { return local(ip); }
            public LocalProxy.State status(String ip, boolean register) { return LocalProxy.State.APPROVED; }
            public void bytes(String ip, long sent, long received) { }
        };
        try (ServerSocket tls = SSLServerSocketFactory.getDefault().createServerSocket(0, 2, loop);
             ServerSocket reset = new ServerSocket(0, 2, loop);
             LocalProxy proxy = new LocalProxy(loop, 0, gate, (host, port) -> {
                 if (port != 443) throw new IOException("Unexpected port");
                 if ("ok.invalid".equals(host)) return new Socket(loop, tls.getLocalPort());
                 if ("reset.invalid".equals(host)) return new Socket(loop, reset.getLocalPort());
                 throw new IOException("Synthetic dial failure");
             })) {
            tls.setSoTimeout(5000);
            reset.setSoTimeout(5000);
            check(proxy.port(), tls, "ok.invalid", "200/200");
            check(proxy.port(), null, "fail.invalid", "502/000");
            check(proxy.port(), reset, "reset.invalid", "200/000");
            check(proxy.port(), tls, "ok.invalid", "200/200");
            long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(2);
            String summary;
            do {
                summary = proxy.diagnostics("127.0.0.1");
                if (summary.contains("Reply 2") && summary.contains("No reply 1")) break;
                Thread.sleep(10);
            } while (System.nanoTime() < deadline);
            if (!summary.contains("Requests 4 · TCP 3 · Reply 2") || !summary.contains("TCP fail 1")
                    || !summary.contains("No reply 1") || summary.contains(".invalid"))
                throw new AssertionError("Unexpected diagnostics " + summary);
            System.out.println(summary);
        }
        System.out.println("HTTPS PASS: verified certificate and payload, dial failure, reset and recovery");
    }
}
