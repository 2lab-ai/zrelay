package ai.twolab.relay;

import java.net.Inet6Address;
import java.net.InetAddress;
import java.util.Arrays;

public final class UpstreamTest {
    private static InetAddress ip(String literal) throws Exception {
        return InetAddress.getByName(literal);
    }

    private static void expect(InetAddress[] actual, InetAddress... expected) {
        if (!Arrays.equals(actual, expected)) throw new AssertionError("Unexpected routes "
                + Arrays.toString(actual) + " expected " + Arrays.toString(expected));
    }

    private static void check(boolean ok) {
        if (!ok) throw new AssertionError();
    }

    public static void main(String[] args) throws Exception {
        InetAddress a = ip("8.8.8.8"), b = ip("1.1.1.1"), c = ip("9.9.9.9");
        InetAddress a6 = ip("2606:4700:4700::1111"), b6 = ip("2001:4860:4860::8888");
        InetAddress local = ip("192.168.49.1");
        InetAddress translated = ip("64:ff9b::808:808");
        byte[] prefix = ip("64:ff9b::").getAddress();
        expect(Upstream.candidates(new InetAddress[]{local, null, a6, a6, b6, local, a, b, c}, null, 0),
                a6, a, b6, b, c);
        expect(Upstream.candidates(new InetAddress[]{a, b, c, a6}, null, 0), a, a6, b, c);
        expect(Upstream.candidates(new InetAddress[]{a, local, b, a}, null, 0), a, b);
        expect(Upstream.candidates(new InetAddress[]{local, ip("::1"), translated}, null, 0));
        expect(Upstream.candidates(new InetAddress[0], null, 0));
        expect(Upstream.candidates(new InetAddress[]{translated, a6, a, local}, prefix, 96),
                translated, a, a6);
        expect(Upstream.candidates(new InetAddress[]{translated}, ip("2606:4700::").getAddress(), 96));
        expect(Upstream.candidates(new InetAddress[]{translated}, prefix, 64));
        expect(Upstream.candidates(new InetAddress[]{translated, a}, new byte[4], 96), a);
        for (String embedded : new String[]{"127.0.0.1", "0.0.0.0", "10.1.2.3", "172.31.1.2",
                "192.168.49.1", "169.254.169.254", "100.64.1.1", "198.18.0.1", "224.0.0.1",
                "192.0.2.1", "255.255.255.255"}) {
            expect(Upstream.candidates(new InetAddress[]{ip("64:ff9b::" + embedded)}, prefix, 96));
        }
        byte[] global = ip("2606:4700:ab:cd::").getAddress();
        InetAddress safe = ip("2606:4700:ab:cd::808:808"), privateIp = ip("2606:4700:ab:cd::a00:1");
        check(NetworkPolicy.publicIP(privateIp));
        expect(Upstream.candidates(new InetAddress[]{safe, privateIp, a6}, global, 96), safe, a6);
        expect(Upstream.candidates(new InetAddress[]{safe, privateIp, a6}, global, 64), a6);
        expect(Upstream.candidates(new InetAddress[]{ip("fd00::808:808")}, ip("fd00::").getAddress(), 96));
        byte[] mapped = new byte[16];
        mapped[10] = mapped[11] = (byte) 255;
        Inet6Address mappedV6 = Inet6Address.getByAddress(null, mapped, -1);
        expect(Upstream.candidates(new InetAddress[]{mappedV6}, mapped, 96));
        check(Upstream.timeout(0, 1) == 0 && Upstream.timeout(-20, 2) == 0);
        check(Upstream.timeout(10000, 0) == 0 && Upstream.timeout(10000, 1) == 4500);
        check(Upstream.timeout(10000, 2) == 1500 && Upstream.timeout(4, 2) == 2);
        check(Upstream.timeout(10, 1) == 10 && Upstream.timeout(1, 50) == 1);
        System.out.println("UpstreamTest PASS: native IP, DNS filtering, NAT64, family fallback and deadlines");
    }
}
