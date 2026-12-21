package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.util.Arrays;

/** Offline Wi-Fi QR symbols. ISO/IEC 18004 Model 2, byte mode, error correction M. */
final class WifiJoinQr {
    private static String escape(String value) {
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < value.length(); i++) {
            char c = value.charAt(i);
            if (Character.isISOControl(c)) throw new IllegalArgumentException();
            if ("\\;:,\"".indexOf(c) >= 0) out.append('\\');
            out.append(c);
        }
        return out.toString();
    }

    // Connect waits for the phone identity when discovery is on. Manual profiles omit the pin.
    static String identity(boolean discovery, boolean ready, String fingerprint) {
        if (!discovery) return "";
        return ready && fingerprint != null && !fingerprint.isEmpty() ? fingerprint : null;
    }

    static String payload(String ssid, String password, String fingerprint) {
        if (ssid.isEmpty() || ssid.getBytes(StandardCharsets.UTF_8).length > 32 ||
                password.length() < 8 || password.getBytes(StandardCharsets.UTF_8).length > 63 ||
                !(fingerprint.isEmpty() || fingerprint.matches("[0-9A-F]{64}")))
            throw new IllegalArgumentException();
        return "WIFI:T:WPA;S:" + escape(ssid) + ";P:" + escape(password)
                + (fingerprint.isEmpty() ? "" : ";Z:" + fingerprint) + ";;";
    }

    /** Standard Android Wi-Fi QR for a guest device. It carries no Mac identity. */
    static String guestPayload(String ssid, String password) {
        return payload(ssid, password, "");
    }

    /** A local setup or PAC URL shown after association. QR never changes proxy settings. */
    static String localUrl(String host, int port, String path) {
        if (host == null || !privateIpv4(host) || port < 1024 || port > 65535 ||
                !("/guest".equals(path) || "/proxy.pac".equals(path)))
            throw new IllegalArgumentException();
        return "http://" + host + ":" + port + path;
    }

    private static boolean privateIpv4(String host) {
        String[] octets = host.split("\\.", -1);
        if (octets.length != 4) return false;
        int[] value = new int[4];
        for (int i = 0; i < 4; i++) {
            if (!octets[i].matches("0|[1-9][0-9]{0,2}")) return false;
            value[i] = Integer.parseInt(octets[i]);
            if (value[i] > 255) return false;
        }
        return value[0] == 10 || value[0] == 192 && value[1] == 168 ||
                value[0] == 172 && value[1] >= 16 && value[1] <= 31;
    }

    // Version, total data codewords, block count, parity codewords per block.
    // Version 12 holds even a fully escaped 32-byte name, 63-byte key and 64-digit identity.
    private static final int[][] FORMATS = {
        {4, 64, 2, 18}, {6, 108, 4, 16}, {8, 154, 4, 22},
        {10, 216, 5, 26}, {12, 290, 8, 22}
    };

    static boolean[][] encode(String payload) {
        byte[] bytes = payload.getBytes(StandardCharsets.UTF_8);
        for (int[] spec : FORMATS) {
            int version = spec[0], header = version < 10 ? 2 : 3;
            if (bytes.length + header > spec[1]) continue;
            // Four mode bits, 8 or 16 length bits, the bytes and a four-bit terminator.
            int[] data = new int[spec[1]];
            data[0] = 0x40 | (bytes.length >>> (header == 2 ? 4 : 12));
            if (header == 3) data[1] = (bytes.length >>> 4) & 255;
            int p = header - 1;
            data[p] = (bytes.length & 15) << 4;
            for (byte b : bytes) {
                data[p++] |= (b & 255) >>> 4;
                data[p] = (b & 15) << 4;
            }
            for (int i = p + 1; i < data.length; i++) data[i] = (i - p) % 2 == 1 ? 0xEC : 0x11;
            return new WifiJoinQr(version).place(interleave(data, spec[2], spec[3]));
        }
        throw new IllegalArgumentException();
    }

    private static int multiply(int a, int b) {
        int product = 0;
        while (b != 0) {
            if ((b & 1) != 0) product ^= a;
            b >>>= 1;
            a <<= 1;
            if (a > 255) a ^= 0x11D;
        }
        return product;
    }

    // Reed-Solomon over GF(256). The shorter blocks precede the longer ones.
    private static int[] interleave(int[] data, int blocks, int ecc) {
        int[] generator = new int[ecc + 1];
        generator[0] = 1;
        int root = 1;
        for (int degree = 1; degree <= ecc; degree++) {
            for (int i = degree; i > 0; i--) generator[i] ^= multiply(root, generator[i - 1]);
            root = multiply(root, 2);
        }
        int[] stream = new int[data.length + blocks * ecc];
        int shortCount = blocks - data.length % blocks, width = data.length / blocks, pos = 0;
        for (int b = 0; b < blocks; b++) {
            int count = width + (b >= shortCount ? 1 : 0);
            int[] block = Arrays.copyOfRange(data, pos, pos + count + ecc);
            Arrays.fill(block, count, block.length, 0);
            for (int i = 0; i < count; i++) {
                stream[i * blocks + b - (i == width ? shortCount : 0)] = data[pos++];
                int lead = block[i];
                for (int j = 1; j <= ecc; j++) block[i + j] ^= multiply(lead, generator[j]);
            }
            for (int i = 0; i < ecc; i++) stream[data.length + i * blocks + b] = block[count + i];
        }
        return stream;
    }

    private final int side;
    private final boolean[][] fixed, modules;

    private WifiJoinQr(int version) {
        side = 17 + 4 * version;
        fixed = new boolean[side][side];
        modules = new boolean[side][side];
        for (int i = 0; i < side; i++) {
            mark(6, i, i % 2 == 0);
            mark(i, 6, i % 2 == 0);
        }
        square(3, 3, 4);
        square(side - 4, 3, 4);
        square(3, side - 4, 4);
        int last = side - 7;
        int[] centers = version < 7 ? new int[]{6, last} : new int[]{6, side / 2, last};
        for (int x : centers) for (int y : centers)
            if (!(x == 6 && (y == 6 || y == last) || y == 6 && x == last))
                square(x, y, 2);
        if (version >= 7) {
            int code = bch(version, 12, 0x1F25);
            for (int i = 0; i < 18; i++) {
                int a = side - 11 + i % 3, b = i / 3;
                mark(a, b, bit(code, i));
                mark(b, a, bit(code, i));
            }
        }
        format(0);
    }

    private void mark(int x, int y, boolean black) {
        fixed[y][x] = true;
        modules[y][x] = black;
    }

    private void square(int cx, int cy, int radius) {
        for (int y = Math.max(0, cy - radius); y <= Math.min(side - 1, cy + radius); y++)
            for (int x = Math.max(0, cx - radius); x <= Math.min(side - 1, cx + radius); x++) {
                int distance = Math.max(Math.abs(x - cx), Math.abs(y - cy));
                mark(x, y, radius == 4 ? distance < 2 || distance == 3 : distance != 1);
            }
    }

    private static boolean bit(int code, int i) { return (code & (1 << i)) != 0; }

    private static int bch(int value, int width, int polynomial) {
        int bits = value << width, rest = bits;
        for (int i = Integer.highestOneBit(value); i != 0; i >>>= 1)
            if ((rest & (i << width)) != 0) rest ^= i * polynomial;
        return bits | rest;
    }

    private void format(int mask) {
        int code = bch(mask, 10, 0x537) ^ 0x5412; // M = 00
        for (int i = 0; i < 15; i++) {
            boolean dark = bit(code, i);
            if (i < 8) {
                mark(8, i < 6 ? i : i + 1, dark);
                mark(side - 1 - i, 8, dark);
            } else {
                mark(i == 8 ? 7 : 14 - i, 8, dark);
                mark(8, side - 15 + i, dark);
            }
        }
        mark(8, side - 8, true);
    }

    private boolean[][] place(int[] stream) {
        int p = 0;
        boolean up = true;
        for (int col = side - 1; col > 0; col -= 2) {
            if (col == 6) col--;
            for (int i = 0; i < side; i++) {
                int y = up ? side - 1 - i : i;
                for (int x = col; x >= col - 1; x--) {
                    if (fixed[y][x]) continue;
                    modules[y][x] = p < 8 * stream.length && bit(stream[p / 8], 7 - p % 8);
                    p++;
                }
            }
            up = !up;
        }
        if (p < stream.length * 8 || p >= stream.length * 8 + 8) throw new IllegalStateException();
        int best = 0, minimum = Integer.MAX_VALUE;
        for (int mask = 0; mask < 8; mask++) {
            format(mask);
            apply(mask);
            int score = penalty();
            if (score < minimum) { best = mask; minimum = score; }
            apply(mask);
        }
        format(best);
        apply(best);
        return modules;
    }

    private void apply(int mask) {
        for (int y = 0; y < side; y++) for (int x = 0; x < side; x++) {
            if (fixed[y][x]) continue;
            int product = x * y, sum = x + y, value;
            switch (mask) {
                case 0: value = sum % 2; break;
                case 1: value = y % 2; break;
                case 2: value = x % 3; break;
                case 3: value = sum % 3; break;
                case 4: value = (x / 3 + y / 2) % 2; break;
                case 5: value = product % 2 + product % 3; break;
                case 6: value = (product % 2 + product % 3) % 2; break;
                default: value = (sum % 2 + product % 3) % 2;
            }
            if (value == 0) modules[y][x] ^= true;
        }
    }

    private int penalty() {
        int cost = 0, dark = 0;
        for (int i = 0; i < side; i++) {
            for (int direction = 0; direction < 2; direction++) {
                int run = 0, history = 0;
                boolean last = false;
                for (int j = 0; j < side; j++) {
                    boolean black = direction == 0 ? modules[i][j] : modules[j][i];
                    run = black == last ? run + 1 : 1;
                    last = black;
                    if (run >= 5) cost += run == 5 ? 3 : 1;
                    history = (history * 2 + (black ? 1 : 0)) & 0x7FF;
                    if (j >= 10 && (history == 0x05D || history == 0x5D0)) cost += 40;
                    if (direction == 0) {
                        if (black) dark++;
                        if (i > 0 && j > 0 && black == modules[i - 1][j] &&
                                black == modules[i][j - 1] && black == modules[i - 1][j - 1]) cost += 3;
                    }
                }
            }
        }
        return cost + 10 * (Math.abs(20 * dark - 10 * side * side) / (side * side));
    }
}
