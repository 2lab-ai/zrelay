package ai.twolab.relay;

import java.io.IOException;
import java.net.InetAddress;
import java.net.SocketTimeoutException;

/** Send a single Echo on the network that supplied the vetted address. */
final class IcmpEcho {
    private IcmpEcho() {}

    static long ping(long networkHandle, InetAddress address) throws IOException {
        try {
            System.loadLibrary("zrelay");
            long micros = probe(networkHandle, address.getAddress());
            if (micros == -2) throw new SocketTimeoutException("ICMP Echo timed out");
            if (micros < 0) throw new IOException("ICMP Echo unavailable");
            return micros;
        } catch (LinkageError | SecurityException denied) {
            throw new IOException("ICMP Echo unavailable", denied);
        }
    }

    private static native long probe(long networkHandle, byte[] address);
}
