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
            return result(probe(networkHandle, address.getAddress()));
        } catch (LinkageError | SecurityException denied) {
            throw new IOException("ICMP Echo unavailable", denied);
        }
    }

    static long result(long micros) throws IOException {
        if (micros == -2) throw new SocketTimeoutException("ICMP Echo timed out");
        if (micros == -3) throw new LocalProxy.EchoReplyFailure();
        if (micros < 0) throw new IOException("ICMP Echo unavailable");
        return micros;
    }

    private static native long probe(long networkHandle, byte[] address);
}
