package ai.twolab.relay;

import java.io.DataInputStream;
import java.io.IOException;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.channels.DatagramChannel;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;

/** The wire endpoints are real. All target connections stay on loopback. */
public final class TunnelFixture {
    private static final String LOCAL = "127.0.0.1";
    private static final String TARGET = "1.1.1.1";
    private static final LocalProxy.Gate GATE = new LocalProxy.Gate() {
        public boolean local(String ip) { return LOCAL.equals(ip); }
        public LocalProxy.State status(String ip, boolean register) {
            return local(ip) ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
        }
        public boolean allowed(String ip) { return local(ip); }
        public void bytes(String ip, long up, long down) {}
    };

    public static void main(String[] args) throws Exception {
        Inet4Address loop = (Inet4Address) InetAddress.getByName(LOCAL);
        try (ServerSocket ssh = new ServerSocket(0, 1, loop);
             DatagramSocket sink = new DatagramSocket(0, loop);
             LocalProxy proxy = new LocalProxy(loop, 0, GATE, (host, port) -> {
                 if (!TARGET.equals(host) || port != 22) throw new IOException("Unexpected TCP target");
                 return new Socket(loop, ssh.getLocalPort());
             }, false, true, false, LocalProxy.MIN_SESSIONS, null, ConnectDownloads.NONE, true)) {
            TunnelDatagrams.Uplink uplink = new TunnelDatagrams.Uplink() {
                public DatagramChannel open(InetAddress ip, int port) throws IOException {
                    if (!TARGET.equals(ip.getHostAddress()) || port != 53) throw new IOException("Unexpected UDP target");
                    return DatagramChannel.open().connect(sink.getLocalSocketAddress());
                }
                public byte[] echo(Inet4Address target, byte[] body) {
                    if (!TARGET.equals(target.getHostAddress()) || TunnelDatagrams.checksum(body) != 0)
                        throw new AssertionError("Unexpected ICMP request");
                    byte[] reply = body.clone();
                    reply[0] = reply[2] = reply[3] = 0;
                    int sum = TunnelDatagrams.checksum(reply);
                    reply[2] = (byte) (sum >>> 8);
                    reply[3] = (byte) sum;
                    return reply;
                }
            };
            proxy.setTunnelDatagrams(new TunnelDatagrams(loop, proxy.port(), GATE, uplink));
            ssh.setSoTimeout(10000);
            sink.setSoTimeout(10000);
            System.out.println(proxy.port());
            System.out.flush();
            try (Socket socket = ssh.accept()) {
                socket.setSoTimeout(5000);
                socket.getOutputStream().write("SSH-2.0-Fixture\r\n".getBytes(StandardCharsets.US_ASCII));
                byte[] expected = "SSH-2.0-Connect\r\n".getBytes(StandardCharsets.US_ASCII);
                byte[] input = new byte[expected.length];
                new DataInputStream(socket.getInputStream()).readFully(input);
                if (!Arrays.equals(input, expected)) throw new AssertionError("Wrong client identification");
                socket.getOutputStream().write(new byte[]{'o','k'});
            }
            DatagramPacket data = new DatagramPacket(new byte[1450], 1450);
            sink.receive(data);
            if (!loop.equals(data.getAddress())) throw new AssertionError("Unexpected peer");
            sink.send(data);
            // Keep the actual datagram worker alive for the final ping.
            System.in.read();
        }
    }
}
