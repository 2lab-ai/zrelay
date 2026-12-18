package ai.twolab.relay;

import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;

/** The APK is immutable. Only a packaged desktop archive and its matching sidecar can be served. */
final class ConnectDownloads {
    // Same upper bound as the APK and AAB asset verifier.
    private static final long MAX_ARCHIVE_BYTES = 32L * 1024 * 1024;

    interface Source {
        long length(String asset) throws IOException;
        InputStream open(String asset) throws IOException;
    }

    static final class File {
        final String name, type;
        final long size;
        final String sha256;
        private final Source source;

        private File(Source source, String name, String type, long size, String sha256) {
            this.source = source;
            this.name = name;
            this.type = type;
            this.size = size;
            this.sha256 = sha256;
        }

        private String asset() { return "connect/" + name; }
        String path() { return "/" + asset(); }
        InputStream open() throws IOException { return source.open(asset()); }
    }

    static final ConnectDownloads NONE = new ConnectDownloads();
    private final Map<String, File> files = new HashMap<>();

    private ConnectDownloads() {}

    ConnectDownloads(Source source) {
        for (String os : new String[]{"macos", "windows", "linux"}) {
            for (String cpu : new String[]{"arm64", "amd64"}) {
                String name = filename(os, cpu);
                try {
                    String suffix = "  " + name + "\n";
                    File digest = new File(source, name + ".sha256", "text/plain; charset=us-ascii",
                            64 + suffix.length(), null);
                    String sha256;
                    // The packager verifies the digest. Check the small sidecar first.
                    try (DataInputStream in = new DataInputStream(digest.open())) {
                        byte[] bytes = new byte[(int)digest.size];
                        in.readFully(bytes);
                        String line = new String(bytes, StandardCharsets.US_ASCII);
                        if (in.read() != -1 || !line.endsWith(suffix)
                                || !line.substring(0, 64).matches("[0-9a-f]{64}")) continue;
                        sha256 = line.substring(0, 64);
                    }
                    long size = archiveLength(source, "connect/" + name);
                    if (size <= 0 || size > MAX_ARCHIVE_BYTES) continue;
                    File zip = new File(source, name, "application/zip", size, sha256);
                    files.put(zip.path(), zip);
                    files.put(digest.path(), digest);
                } catch (IOException missing) {
                    // Never advertise a missing or unreadable asset.
                }
            }
        }
    }

    private static long archiveLength(Source source, String asset) throws IOException {
        try {
            long size = source.length(asset);
            if (size >= 0) return size;
        } catch (IOException unavailable) {
            // Android openFd requires an uncompressed APK entry. Split APKs can compress assets.
        }
        // Count the decoded bytes once on the setup worker. available() is not a length.
        try (InputStream in = source.open(asset)) {
            byte[] chunk = new byte[65536];
            long size = 0;
            for (int n; (n = in.read(chunk)) != -1;) {
                if (n == 0 || Thread.currentThread().isInterrupted()) throw new IOException();
                size += n;
                if (size > MAX_ARCHIVE_BYTES) throw new IOException();
            }
            return size;
        }
    }

    private static String filename(String os, String cpu) {
        return "zRelay-Connect-" + os + "-" + cpu + ".zip";
    }

    boolean available() { return !files.isEmpty(); }
    File archive(String os, String cpu) { return find("/connect/" + filename(os, cpu)); }

    // Never pass a request path to the asset manager, including after URL decoding.
    File find(String path) { return files.get(path); }
}
