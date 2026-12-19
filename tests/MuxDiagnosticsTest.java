package ai.twolab.relay;

import java.io.*;
import java.net.*;
import java.nio.channels.DatagramChannel;
import java.nio.channels.SocketChannel;
import java.util.Arrays;
import java.util.HashSet;

/** Verify the counters the phone displays, with no traffic leaving loopback. */
public final class MuxDiagnosticsTest {
    private static final String IP = "127.0.0.1";
    private static final byte[] TCP = {1, 1, 1, 1, 1, (byte)187};

    private static void send(Socket c, int type, int id, byte... payload) throws IOException {
        DataOutputStream out = new DataOutputStream(c.getOutputStream());
        out.writeByte(type);
        out.writeInt(id);
        out.writeShort(payload.length);
        out.write(payload);
    }

    private static void frame(Socket c, int type, int id) throws IOException {
        DataInputStream in = new DataInputStream(c.getInputStream());
        int kind = in.readUnsignedByte(), stream = in.readInt(), bytes = in.readUnsignedShort();
        if (kind != type || stream != id || bytes != (type == 8 ? 4 : 0))
            throw new AssertionError("Unexpected frame " + kind + "/" + stream + "/" + bytes);
        if (type == 8 && in.readInt() != 1) throw new AssertionError("Missing credit");
    }

    private static void expect(LocalProxy server, String... lines) {
        String summary = server.diagnostics(IP);
        String[] actual = summary.split("\n");
        if (actual.length != lines.length ||
                !new HashSet<>(Arrays.asList(actual)).equals(new HashSet<>(Arrays.asList(lines)))) {
            throw new AssertionError("Unexpected diagnostics: " + summary);
        }
    }

    public static void main(String[] args) throws Exception {
        Inet4Address loop = (Inet4Address) InetAddress.getByName(IP);
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            public boolean local(String ip) { return IP.equals(ip); }
            public boolean allowed(String ip) { return local(ip); }
            public LocalProxy.State status(String ip, boolean register) {
                return local(ip) ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
            }
            public void bytes(String ip, long sent, long received) {}
        };
        try (ServerSocket origin = new ServerSocket(0, 8, loop);
             DatagramSocket silent = new DatagramSocket(0, loop)) {
            // Retire a temporary listener so this host can reject the pending TCP connect.
            SocketAddress refused;
            try (ServerSocket unused = new ServerSocket(0, 1, loop)) {
                refused = unused.getLocalSocketAddress();
            }
            origin.setSoTimeout(3000);
            silent.setSoTimeout(3000);
            MuxServer.Connector connector = new MuxServer.Connector() {
                public SocketChannel tcp(InetAddress address, int port) throws IOException {
                    if (port == 1) throw new LocalProxy.DialFailure(LocalProxy.Problem.OFFLINE);
                    if (port == 2) throw new IOException("EMFILE");
                    SocketChannel ch = SocketChannel.open();
                    try {
                        ch.configureBlocking(false);
                        ch.connect(port == 3 ? refused : origin.getLocalSocketAddress());
                        return ch;
                    } catch (IOException e) { ch.close(); throw e; }
                }
                public DatagramChannel udp(InetAddress address, int port) throws IOException {
                    if (port != 53) throw new LocalProxy.DialFailure(LocalProxy.Problem.ADDRESS);
                    DatagramChannel ch = DatagramChannel.open();
                    ch.configureBlocking(false);
                    ch.connect(silent.getLocalSocketAddress());
                    return ch;
                }
            };
            try (LocalProxy proxy = new LocalProxy(loop, 0, gate, (h,p) -> { throw new AssertionError("Direct"); },
                        false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, connector);
                 Socket c = new Socket(loop, proxy.port())) {
                c.setSoTimeout(13000);
                c.setTcpNoDelay(true);
                DataOutputStream out = new DataOutputStream(c.getOutputStream());
                out.writeBytes("ZMUX /mux HTTP/1.1\r\nHost: " + IP + ":" + proxy.port() + "\r\n\r\n");
                int tail = 0;
                for (int i = 0; tail != 0x0d0a0d0a; ++i) {
                    int b = c.getInputStream().read();
                    if (i > 512 || b < 0) throw new AssertionError("No upgrade");
                    tail = tail << 8 | b;
                }
                for (int id = 1; id <= 4; ++id) {
                    send(c, id == 4 ? 2 : 1, id, (byte)1,(byte)1,(byte)1,(byte)1,(byte)0,(byte)id);
                    frame(c, id == 2 ? 7 : 6, id);
                }
                expect(proxy, "Requests 4 · TCP 0 · Reply 0", "Offline 1", "Address 1", "TCP fail 1", "At capacity 1");

                // Unanswered upload, a clean empty FIN and a caller-side reset.
                for (int id = 5; id <= 7; ++id) {
                    send(c, 1, id, TCP);
                    frame(c, 3, id);
                    try (Socket peer = origin.accept()) {
                        peer.setSoTimeout(3000);
                        if (id != 6) {
                            send(c, 4, id, (byte)42);
                            frame(c, 8, id);
                            assert peer.getInputStream().read() == 42;
                        }
                        send(c, id == 7 ? 6 : 5, id);
                        assert peer.getInputStream().read() < 0;
                        if (id != 7) {
                            peer.shutdownOutput();
                            frame(c, 5, id);
                        }
                    }
                }
                expect(proxy, "Requests 7 · TCP 3 · Reply 0", "Offline 1", "Address 1", "TCP fail 1",
                        "At capacity 1", "No reply 1");
                send(c, 2, 8, (byte)1,(byte)1,(byte)1,(byte)1,(byte)0,(byte)53);
                frame(c, 3, 8);
                send(c, 4, 8, (byte)42);
                silent.receive(new DatagramPacket(new byte[1], 1));
                c.setSoTimeout(8500);
                frame(c, 6, 8);
                expect(proxy, "Requests 8 · TCP 3 · UDP 1 · Reply 0", "Offline 1", "Address 1", "TCP fail 1",
                        "At capacity 1", "No reply 2");
                assert !proxy.diagnostics("127.0.0.2").contains("No reply");
            }
        }
        System.out.println("Mux diagnostics PASS: typed errors, refusal, pressure, EOF, cancellation and UDP timeout");
    }
}
