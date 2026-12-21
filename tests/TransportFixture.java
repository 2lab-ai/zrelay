package ai.twolab.relay;

import java.net.*;

/** LocalProxy with real loopback echo servers in place of Android DNS and network selection. */
public final class TransportFixture {
    public static void main(String[] args) throws Exception {
        Inet4Address ip = (Inet4Address)InetAddress.getByName("127.0.0.1");
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            public boolean local(String peer) { return peer.equals(ip.getHostAddress()); }
            public LocalProxy.State status(String peer, boolean register) { return LocalProxy.State.APPROVED; }
            public boolean allowed(String peer) { return local(peer); }
            public boolean full(String peer) { return active(peer); }
            public void bytes(String peer, long up, long down) {}
        };
        try (ServerSocket tcp = new ServerSocket(0, 1, ip);
             DatagramSocket udp = new DatagramSocket(0, ip);
             LocalProxy relay = new LocalProxy(ip, 0, gate, (host, port) -> {
                 assert host.equals("echo.invalid") && port == 1;
                 return new Socket(ip, tcp.getLocalPort());
             }, false, true, false, 16, null, ConnectDownloads.NONE, true, (host, port) -> {
                 assert host.equals("echo.invalid") && port == 65535;
                 return new LocalProxy.UdpEndpoint(new DatagramSocket(0, ip),
                         new InetSocketAddress(ip, udp.getLocalPort()));
             }, host -> {
                 assert host.equals("echo.invalid");
                 return () -> 12500L; // deterministic wire test, real probes in tests/native
             })) {
            tcp.setSoTimeout(10000);
            udp.setSoTimeout(10000);
            System.out.println("127.0.0.1:" + relay.port());
            byte[] bytes = new byte[65507];
            try (Socket origin = tcp.accept()) {
                origin.setSoTimeout(5000);
                int n;
                while ((n = origin.getInputStream().read(bytes)) >= 0)
                    origin.getOutputStream().write(bytes, 0, n);
            }
            while (true) {
                DatagramPacket packet = new DatagramPacket(bytes, bytes.length);
                udp.receive(packet);
                udp.send(packet);
            }
        }
    }
}
