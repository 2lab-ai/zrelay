package ai.twolab.relay;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.channels.DatagramChannel;
import java.nio.channels.SocketChannel;
import java.util.concurrent.atomic.AtomicBoolean;

/** The Go test owns every loopback endpoint. Only the destination mapping replaces Android. */
public final class MuxFixture {
    public static void main(String[] args) throws Exception {
        Inet4Address loop = (Inet4Address) InetAddress.getByName("127.0.0.1");
        AtomicBoolean approved = new AtomicBoolean(true);
        SessionMeter meter = new SessionMeter(new LocalProxy.Gate() {
            public boolean local(String peer) { return loop.getHostAddress().equals(peer); }
            public LocalProxy.State status(String peer, boolean register) {
                return allowed(peer) ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
            }
            public boolean allowed(String peer) { return local(peer) && approved.get(); }
            public void bytes(String peer, long up, long down) {}
        }, 64);
        MuxServer.Connector connector = new MuxServer.Connector() {
            private InetSocketAddress target(InetAddress address, int port) throws IOException {
                if (!"1.1.1.1".equals(address.getHostAddress()) || port < 1 || port > args.length)
                    throw new IOException("Unexpected test destination");
                return new InetSocketAddress(loop, Integer.parseInt(args[port - 1]));
            }

            public SocketChannel tcp(InetAddress address, int port) throws IOException {
                InetSocketAddress dst = target(address, port);
                SocketChannel c = SocketChannel.open();
                try {
                    c.configureBlocking(false);
                    c.connect(dst);
                    return c;
                } catch (IOException | RuntimeException e) {
                    c.close();
                    throw e;
                }
            }

            public DatagramChannel udp(InetAddress address, int port) throws IOException {
                InetSocketAddress dst = target(address, port);
                DatagramChannel c = DatagramChannel.open();
                try {
                    c.configureBlocking(false);
                    c.connect(dst);
                    return c;
                } catch (IOException | RuntimeException e) {
                    c.close();
                    throw e;
                }
            }
        };
        LocalProxy.Dialer direct = (host, port) -> {
            if (!"1.1.1.1".equals(host) || port != 1)
                throw new IOException("Unexpected direct destination");
            return new Socket(loop, Integer.parseInt(args[0]));
        };
        try (LocalProxy proxy = new LocalProxy(loop, 0, meter, direct, false, true, false,
                     LocalProxy.DEFAULT_SESSIONS, null, ConnectDownloads.NONE, true, null, null, connector);
             LocalProxy plain = new LocalProxy(loop, 0, meter, direct, false, true, false,
                     128, null, ConnectDownloads.NONE, true, null, null);
             BufferedReader commands = new BufferedReader(new InputStreamReader(System.in, "UTF-8"))) {
            System.out.println(proxy.port() + " " + plain.port());
            for (String cmd; (cmd = commands.readLine()) != null; ) {
                switch (cmd) {
                    case "revoke":
                        approved.set(false);
                        proxy.disconnect(loop.getHostAddress());
                        break;
                    case "grant":
                        approved.set(true);
                        break;
                    case "exhaust":
                        meter.reserve((int) meter.remaining());
                        break;
                    case "total":
                        break;
                    default:
                        throw new IllegalArgumentException(cmd);
                }
                System.out.println(meter.total());
            }
        }
    }
}
