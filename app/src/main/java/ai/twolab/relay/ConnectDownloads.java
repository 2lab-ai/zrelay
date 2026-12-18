package ai.twolab.relay;

import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;

/** The APK is immutable. Only a packaged desktop archive and its matching sidecar can be served. */
final class ConnectDownloads {
    interface Source {
        long length(String asset) throws IOException;
        InputStream open(String asset) throws IOException;
    }

    static final class File {
        final String name, type;
        final long size;
        private final Source source;

        private File(Source source, String name, String type, long size) {
            this.source = source;
            this.name = name;
            this.type = type;
            this.size = size;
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
                    long size = source.length("connect/" + name);
                    if (size <= 0) continue;
                    File zip = new File(source, name, "application/zip", size);
                    String suffix = "  " + name + "\n";
                    File digest = new File(source, name + ".sha256", "text/plain; charset=us-ascii",
                            64 + suffix.length());
                    // The packager verifies the actual digest. Check the small sidecar here
                    // without hashing or loading every desktop ZIP at Wi-Fi startup.
                    try (DataInputStream in = new DataInputStream(digest.open())) {
                        byte[] bytes = new byte[(int)digest.size];
                        in.readFully(bytes);
                        String line = new String(bytes, StandardCharsets.US_ASCII);
                        if (in.read() != -1 || !line.endsWith(suffix)
                                || !line.substring(0, 64).matches("[0-9a-f]{64}")) continue;
                    }
                    files.put(zip.path(), zip);
                    files.put(digest.path(), digest);
                } catch (IOException missing) {
                    // Some distributions do not include desktop downloads.
                }
            }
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
