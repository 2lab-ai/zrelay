package ai.twolab.relay;

import java.io.IOException;
import java.net.Inet6Address;
import java.net.InetAddress;
import java.util.ArrayDeque;
import java.util.Arrays;
import java.util.LinkedHashSet;
import java.util.Set;

/** Choose public endpoints from a single Android Network's DNS result and link properties. */
final class Upstream {
    private Upstream() {}

    private static final byte[] WELL_KNOWN =
            {0, 0x64, (byte) 0xff, (byte) 0x9b, 0, 0, 0, 0, 0, 0, 0, 0};

    static InetAddress[] candidates(InetAddress[] resolved, byte[] nat64Prefix, int prefixLength)
            throws IOException {
        Set<InetAddress> accepted = new LinkedHashSet<>();
        for (InetAddress address : resolved) {
            if (address != null && permitted(address, nat64Prefix, prefixLength)) accepted.add(address);
        }
        // Preserve resolver preference within each family, while giving the other family
        // a chance immediately after the first failure. Dial these exact vetted addresses.
        ArrayDeque<InetAddress> v4 = new ArrayDeque<>(), v6 = new ArrayDeque<>();
        for (InetAddress address : accepted) {
            (address instanceof Inet6Address ? v6 : v4).addLast(address);
        }
        InetAddress[] result = accepted.toArray(new InetAddress[0]);
        boolean preferV6 = result.length > 0 && result[0] instanceof Inet6Address;
        for (int i = 0; i < result.length; i++) {
            boolean useV6 = v4.isEmpty() || (preferV6 && !v6.isEmpty());
            result[i] = (useV6 ? v6 : v4).removeFirst();
            preferV6 = !useV6;
        }
        return result;
    }

    private static boolean permitted(InetAddress ip, byte[] prefix, int length) throws IOException {
        if (!(ip instanceof Inet6Address)) return NetworkPolicy.publicIP(ip);
        if (((Inet6Address) ip).getScopeId() != 0) return false;
        if (prefix == null) return NetworkPolicy.publicIP(ip);
        if (prefix.length != 16 || length < 1 || length > 128) return false;
        byte[] bytes = ip.getAddress();
        for (int bit = 0; bit < length; bit += 8) {
            int mask = 0xff << Math.max(0, bit + 8 - length);
            if (((prefix[bit / 8] ^ bytes[bit / 8]) & mask) != 0) return NetworkPolicy.publicIP(ip);
        }
        // The advertised prefix can itself be in global unicast space. A matching
        // translated address must never fall back to native IPv6 validation.
        if (length != 96) return false;
        if (!NetworkPolicy.publicIP(ip) && !Arrays.equals(WELL_KNOWN, Arrays.copyOf(bytes, 12)))
            return false;
        return NetworkPolicy.publicIP(InetAddress.getByAddress(Arrays.copyOfRange(bytes, 12, 16)));
    }

    /** Milliseconds to spend on this address, including room for a fallback where possible. */
    static int timeout(long remainingMillis, int candidatesLeft) {
        if (remainingMillis <= 0 || candidatesLeft <= 0) return 0;
        if (candidatesLeft == 1) return (int) Math.min(remainingMillis, 4500);
        return (int) Math.min(1500, Math.max(1, remainingMillis / Math.min(candidatesLeft, 6)));
    }
}
