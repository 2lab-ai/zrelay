package ai.twolab.relay;

import java.io.*;
import java.net.*;
import java.nio.ByteBuffer;
import java.nio.channels.DatagramChannel;
import java.nio.channels.SocketChannel;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicInteger;

/** End-to-end loopback checks of admission, framing and the shared forwarding budget. */
public final class MuxServerTest {
    private static final String CRLF = "\r\n", IP = "127.0.0.1";
    private static final byte[] TARGET = {1, 1, 1, 1, 1, (byte)187};
    private static final AtomicInteger dials = new AtomicInteger();

    private static class Gate implements LocalProxy.Gate {
        volatile boolean approved;
        public boolean local(String ip) { return ip.startsWith("127.0.0."); }
        public boolean allowed(String ip) { throw new AssertionError("Refreshed idle grant"); }
        public boolean full(String ip) { return active(ip); }
        public LocalProxy.State status(String ip, boolean register) {
            if (register) throw new AssertionError("Registered through carrier");
            return approved && local(ip) ? LocalProxy.State.APPROVED : LocalProxy.State.BLOCKED;
        }
        public void bytes(String ip, long up, long down) {}
    }

    private static String get(int port, String path) {
        return "GET " + path + " HTTP/1.1\r\nHost: " + IP + ":" + port + "\r\n\r\n";
    }

    private static Socket request(int port, String raw) throws IOException {
        return request(IP, port, raw);
    }

    private static Socket request(String from, int port, String raw) throws IOException {
        Socket c = new Socket(IP, port, InetAddress.getByName(from), 0);
        c.setSoTimeout(3000);
        c.setTcpNoDelay(true);
        c.getOutputStream().write(raw.getBytes(StandardCharsets.US_ASCII));
        return c;
    }

    private static String header(Socket c, int code) throws IOException {
        StringBuilder b = new StringBuilder();
        while (!b.toString().endsWith(CRLF + CRLF)) {
            int ch = c.getInputStream().read();
            if (ch == -1 || b.length() > 4096) throw new EOFException("Incomplete response");
            b.append((char) ch);
        }
        String text = b.toString();
        if (!text.startsWith("HTTP/1.1 " + code + " ")) throw new AssertionError(text);
        return text;
    }

    private static void reject(int port, String raw, int code) throws IOException {
        try (Socket c = request(port, raw)) {
            String reply = header(c, code);
            if (reply.contains("X-ZRelay-UDP-Source:") || reply.contains("X-ZRelay-Mux:") || reply.contains("X-ZRelay-Capacity:"))
                throw new AssertionError("Exposed capabilities");
        }
    }

    private static void send(Socket c, int opcode, int id, byte... payload) throws IOException {
        DataOutputStream out = new DataOutputStream(c.getOutputStream());
        out.writeByte(opcode);
        out.writeInt(id);
        out.writeShort(payload.length);
        out.write(payload);
    }

    private static byte[] receive(Socket s, int opcode, int id, int length) throws IOException {
        DataInputStream in = new DataInputStream(s.getInputStream());
        int kind = in.readUnsignedByte(), stream = in.readInt(), size = in.readUnsignedShort();
        if (kind != opcode || stream != id || size != length)
            throw new AssertionError("Unexpected frame " + kind + "/" + stream + "/" + size);
        byte[] payload = new byte[size];
        in.readFully(payload);
        return payload;
    }

    private static void closed(Socket c) throws IOException {
        try {
            if (c.getInputStream().read() != -1) throw new AssertionError("Unexpected payload");
        } catch (SocketException reset) { /* RESET or EOF both close the connection. */ }
    }

    private static void carrierLimits(int port, String mux) throws IOException {
        // Linux routes the entire loopback block locally. Other hosts can
        // still exercise the per-address limit and immediate replacement.
        int devices = "Linux".equals(System.getProperty("os.name")) ? 4 : 1;
        Socket[] held = new Socket[devices * 4];
        try {
            for (int i = 0; i < held.length; i++) {
                String from = "127.0.0." + (1 + i / 4);
                held[i] = request(from, port, mux);
                header(held[i], 200);
                if (i == 3) reject(port, mux, 503);
            }
            if (devices == 4) {
                try (Socket excess = request("127.0.0.5", port, mux)) { header(excess, 503); }
            }
            try (Socket status = request(port, get(port, "/status"))) {
                assert header(status, 200).contains("X-ZRelay-Mux: 1\r\n");
            }
            held[0].shutdownOutput();
            closed(held[0]);
            try (Socket replacement = request(port, mux)) { header(replacement, 200); }
            // Other carriers must remain usable while one peer reconnects.
            for (int i = 1; i < held.length; i++) {
                send(held[i], 1, 1, (byte)127,(byte)0,(byte)0,(byte)1,(byte)1,(byte)1);
                receive(held[i], 6, 1, 0);
            }
            System.out.println("Carrier limits PASS: " + devices + " IPs, " + held.length
                    + " carriers, status and replacement");
        } finally {
            for (Socket c : held) if (c != null) c.close();
        }
    }

    private static LocalProxy.Capacity capacity(int requested, int open, boolean splice, String line) throws IOException {
        String limits = "Limit                     Soft Limit           Hard Limit           Units\n"
                + "Max stack size            8388608              unlimited            bytes\n" + line;
        return LocalProxy.capacity(requested, true, splice, open, new BufferedReader(new StringReader(limits)));
    }

    private static void descriptorBudget() throws IOException {
        String low = "Max open files            1024                 131072               files\n";
        // 64 in use, 16 for control, 64 for carriers, 192 direct clients and
        // optionally 128 splice descriptors. Each remaining slot needs one origin.
        LocalProxy.Capacity bounded = capacity(32768, 64, true, low);
        assert bounded.streams == 560 && bounded.pipes == 32;
        assert capacity(32768, 64, false, low).streams == 688;
        assert capacity(16, 64, true, low).streams == 16;
        assert capacity(32768, 64, true, "Max open files    131072  131072  files").streams == 32768;
        assert capacity(32768, 64, true, "Max open files    32768  32768  files").streams == 32304;
        assert capacity(32768, 64, true, "Max open files    unlimited  unlimited  files").streams == 32768;
        assert capacity(128, 64, false, "").streams == 128;
        LocalProxy.Capacity small = capacity(32768, 16, true, "Max open files  128  128  files");
        assert small.carriers == 16 && small.streams == 16 && small.pipes == 0;
        LocalProxy.Capacity tiny = capacity(32768, 64, true, "Max open files  128  128  files");
        assert tiny.carriers == 4 && tiny.streams == 16 && tiny.pipes == 0;
    }

    // Map approved numeric targets to owned loopback ports. The real selector,
    // packet accounting and nonblocking sockets remain in use.
    private static final class UdpLab implements MuxServer.Connector, Closeable {
        final DatagramSocket[] origins = new DatagramSocket[17];
        final CopyOnWriteArrayList<DatagramSocket> bound = new CopyOnWriteArrayList<>();
        final byte[] prefix = InetAddress.getByName("64:ff9b::").getAddress();
        volatile Object network = this;
        volatile boolean crowded; // The mobile network takes nothing.

        UdpLab(InetAddress loop) throws IOException {
            for (int i = 0; i < origins.length; i++) {
                origins[i] = new DatagramSocket(0, loop);
                origins[i].setSoTimeout(3000);
            }
        }

        volatile InetSocketAddress server; // of TCP

        public SocketChannel tcp(InetAddress address, int port) throws IOException {
            if (server == null) throw new AssertionError("Unexpected TCP");
            SocketChannel c = SocketChannel.open();
            c.setOption(StandardSocketOptions.SO_SNDBUF, 4096);
            c.configureBlocking(false);
            c.connect(server);
            return c;
        }

        public MuxServer.UdpRoute udp(InetAddress address, int port) throws IOException {
            if (address.isLoopbackAddress()) throw new AssertionError("Private destination reached connector");
            if (Upstream.candidates(new InetAddress[]{address}, prefix, 96).length != 1)
                throw new LocalProxy.DialFailure(LocalProxy.Problem.ADDRESS);
            DatagramSocket dst = origins[port == 53 ? 0 : port - 100];
            return new MuxServer.UdpRoute(network, (InetSocketAddress) dst.getLocalSocketAddress(), new MuxServer.UdpBind() {
                public void bind(DatagramSocket socket) throws IOException {
                    bound.add(socket);
                    if (port == 100) throw new SocketException("ENOBUFS");
                }
                public int send(DatagramChannel channel, ByteBuffer b, SocketAddress peer) throws IOException {
                    return crowded ? 0 : channel.send(b, peer);
                }
            });
        }

        public void close() { for (DatagramSocket s : origins) s.close(); }
    }

    private static byte[] target(String ip, int port, int token) throws IOException {
        byte[] address = InetAddress.getByName(ip).getAddress();
        return ByteBuffer.allocate(address.length + 4).put(address).putShort((short) port).putShort((short) token).array();
    }

    private static void openUDP(Socket c, int id, int port) throws IOException {
        send(c, 9, id, target("1.1.1.1", port, 65535));
        receive(c, 3, id, 0);
    }

    private static SocketAddress upload(Socket c, int id, DatagramSocket dst, byte... payload) throws IOException {
        send(c, 4, id, payload);
        DatagramPacket packet = new DatagramPacket(new byte[payload.length + 1], payload.length + 1);
        dst.receive(packet);
        if (!Arrays.equals(payload, Arrays.copyOf(packet.getData(), packet.getLength())))
            throw new AssertionError("UDP payload or boundary changed");
        return packet.getSocketAddress();
    }

    private static void reply(DatagramSocket from, SocketAddress dst, byte... payload) throws IOException {
        from.send(new DatagramPacket(payload, payload.length, dst));
    }

    private static void sharedUDP(Inet4Address loop) throws Exception {
        Gate gate = new Gate();
        SessionMeter meter = new SessionMeter(gate, 1);
        try (UdpLab lab = new UdpLab(loop);
             LocalProxy proxy = new LocalProxy(loop, 0, meter, (h,p) -> { throw new AssertionError("Direct"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, lab)) {
            int port = proxy.port();
            String mux = get(port, "/mux").replace("GET ", "ZMUX ");
            reject(port, mux, 403);
            gate.approved = true;
            for (byte[] invalid : new byte[][] {TARGET, new byte[18], target("1.1.1.1", 101, 0),
                    target("1.1.1.1", 0, 1)}) {
                try (Socket c = request(port, mux)) {
                    header(c, 200);
                    send(c, 9, 1, invalid);
                    closed(c);
                }
            }
            assert lab.bound.isEmpty();
            DatagramSocket a = lab.origins[1], b = lab.origins[2], unrelated = lab.origins[3];
            try (Socket c = request(port, mux); Socket other = request(port, mux)) {
                header(c, 200);
                header(other, 200);
                openUDP(c, 1, 101);
                openUDP(c, 2, 102);
                assert lab.bound.size() == 1 && !lab.bound.get(0).getChannel().isBlocking();
                SocketAddress source = upload(c, 1, a, (byte)7);
                reply(unrelated, source, (byte)1);
                if ("Linux".equals(System.getProperty("os.name"))) {
                    try (DatagramSocket wrongIP = new DatagramSocket(a.getLocalPort(), InetAddress.getByName("127.0.0.2"))) {
                        reply(wrongIP, source, (byte)1);
                    }
                }
                reply(b, source, (byte)2); // OPEN without a successful send grants no reply access.
                reply(a, source, (byte)3);
                assert receive(c, 4, 1, 1)[0] == 3;
                for (int i = 0; i < 2; i++) meter.answered(1); // Three make a usual time.
                int took = meter.recent.reply(meter.now());
                assert took > 0 && took < 3000 : took;
                assert source.equals(upload(c, 2, b)); // Empty packets count as sends.
                reply(b, source);
                receive(c, 4, 2, 0);
                assert meter.total() == 2 && meter.remaining() == 999998;

                send(c, 9, 3, target("1.1.1.1", 101, 65535)); // Duplicate must not replace the owner.
                receive(c, 6, 3, 0);
                send(c, 9, 4, target(IP, 103, 65535));
                receive(c, 6, 4, 0);
                send(c, 9, 5, target("64:ff9b::101:101", 101, 65535));
                receive(c, 3, 5, 0);
                assert !source.equals(upload(c, 5, a, (byte)4)); // Other address family.
                send(c, 9, 6, target("64:ff9b::a00:1", 103, 65535)); // Private NAT64 on reuse.
                receive(c, 6, 6, 0);
                send(c, 6, 5);
                openUDP(other, 1, 101);
                assert !source.equals(upload(other, 1, a, (byte)5));
                send(other, 6, 1);
                send(other, 9, 2, target(IP, 103, 65535));
                receive(other, 6, 2, 0);
                lab.network = new Object();
                openUDP(c, 7, 101);
                assert !source.equals(upload(c, 7, a, (byte)6)); // Same carrier, other network.
                send(c, 6, 7);
                lab.network = lab;
                reply(a, source, (byte)7);
                assert receive(c, 4, 1, 1)[0] == 7;

                send(c, 6, 1);
                send(c, 4, 1, (byte)8); // Canceled stream.
                openUDP(c, 8, 53);
                reply(a, source, (byte)9);
                reply(b, source, (byte)10);
                assert receive(c, 4, 2, 1)[0] == 10;
                assert source.equals(upload(c, 8, lab.origins[0], (byte)11));
                for (int i = 0; i < 2; i++) meter.asked(i); // Three questions make a break.
                c.setSoTimeout(8500);
                receive(c, 6, 8, 0);
                assert meter.recent.reply(meter.now()) == SessionMeter.Recent.NONE : "a DNS question without an answer";
                c.setSoTimeout(3000);
                reply(lab.origins[0], source, (byte)12);
                reply(b, source, (byte)13);
                assert receive(c, 4, 2, 1)[0] == 13;
                assert !lab.bound.get(0).isClosed();
                send(c, 6, 2);
                send(c, 9, 9, target("1.1.1.1", 100, 65535));
                receive(c, 7, 9, 0);
                for (DatagramSocket socket : lab.bound) assert socket.isClosed();

                // Logical streams each consume a permit even with just one descriptor.
                for (int i = 0; i < 16; i++) openUDP(c, 10 + i, 101 + i);
                send(c, 9, 26, target("1.1.1.1", 53, 65535));
                receive(c, 7, 26, 0);
                send(c, 6, 10);
                openUDP(c, 27, 101);
                for (int i = 11; i < 26; i++) send(c, 6, i);
                openUDP(c, 28, 102);
                // A failed upstream socket retires its members without
                // taking down the carrier or an independent source.
                send(c, 9, 29, target("1.1.1.1", 103, 44));
                receive(c, 3, 29, 0);
                lab.bound.get(lab.bound.size() - 1).close();
                receive(c, 6, 29, 0);
                long accounted = meter.total();
                meter.reserve((int)meter.remaining() - 3);
                send(c, 4, 27, (byte)1, (byte)2, (byte)3, (byte)4);
                receive(c, 6, 27, 0);
                assert meter.remaining() == 3;
                a.setSoTimeout(150);
                try {
                    a.receive(new DatagramPacket(new byte[4], 4));
                    throw new AssertionError("Canceled or over-budget UDP escaped");
                } catch (SocketTimeoutException expected) { }
                source = upload(c, 28, b, (byte)14);
                reply(b, source, (byte)1, (byte)2, (byte)3);
                receive(c, 6, 28, 0);
                assert meter.remaining() == 2 && meter.total() == accounted + 1;
                openUDP(c, 30, 102);
                source = upload(c, 30, b, (byte)15);
                gate.approved = false;
                reply(b, source, (byte)16);
                proxy.disconnect(IP);
                closed(c);
                closed(other);
                assert meter.remaining() == 1;
                reject(port, mux, 403);
            }
        }
        System.out.println("Shared UDP PASS: source isolation, exact replies, NAT64, expiry, cleanup, quota and revoke");
    }

    // No connection opens at all. That is no reply too, although no data ever left.
    private static void nothingOpens(Inet4Address loop) throws Exception {
        Gate gate = new Gate() {
            @Override public boolean allowed(String ip) { return true; } // Browsers ask here.
        };
        gate.approved = true;
        java.util.concurrent.atomic.AtomicLong clock = new java.util.concurrent.atomic.AtomicLong(1_000_000);
        SessionMeter meter = new SessionMeter(gate, 0, clock::get);
        try (LocalProxy proxy = new LocalProxy(loop, 0, meter, (h,p) -> { throw new LocalProxy.DialFailure(LocalProxy.Problem.DNS); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, new MuxServer.Connector() {
                         public SocketChannel tcp(InetAddress address, int port) throws IOException {
                             if (port == 80) throw new ConnectException("Connection refused");
                             throw new NoRouteToHostException();
                         }
                         public MuxServer.UdpRoute udp(InetAddress address, int port) { throw new AssertionError("Unexpected UDP"); }
                     })) {
            try (Socket c = request(proxy.port(), get(proxy.port(), "/mux").replace("GET ", "ZMUX "))) {
                header(c, 200);
                // Four sites refuse, one site fails four times, then two more fail.
                int id = 0;
                for (int[] site : new int[][]{{1, 80}, {2, 80}, {3, 80}, {4, 80}, {5, 187}, {5, 187}, {5, 187}, {5, 187}, {6, 187}, {7, 187}}) {
                    if (site[0] == 6) {
                        clock.addAndGet(5_500);
                        assert meter.recent.reply(meter.now()) == 0 : "one dead site";
                    }
                    send(c, 1, ++id, new byte[]{1, 1, 1, (byte) site[0], (byte) (site[1] >> 8), (byte) site[1]});
                    receive(c, 6, id, 0);
                }
                clock.addAndGet(5_500);
                assert meter.recent.reply(meter.now()) == SessionMeter.Recent.NONE : "a laptop";
            }
            clock.addAndGet(60_000);
            assert meter.recent.reply(meter.now()) == 0;
            for (int i = 0; i < 3; i++) try (Socket c = request(proxy.port(), "CONNECT " + i + ".example.com:443 HTTP/1.1\r\nHost: " + i + ".example.com:443\r\n\r\n")) {
                while (c.getInputStream().read() != -1) { }
            }
            clock.addAndGet(5_500);
            assert meter.recent.reply(meter.now()) == SessionMeter.Recent.NONE : "a browser";
        }
        System.out.println("Nothing opens PASS: laptops and browsers count connections that fail");
    }

    // A crowded network loses datagrams. The flow itself, its source port and the
    // flows next to it stay, and the newest datagrams still arrive.
    private static void crowdedUDP(Inet4Address loop) throws Exception {
        Gate gate = new Gate();
        gate.approved = true;
        try (UdpLab lab = new UdpLab(loop);
             LocalProxy proxy = new LocalProxy(loop, 0, new SessionMeter(gate, 64), (h,p) -> { throw new AssertionError("Direct"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, lab);
             Socket c = request(proxy.port(), get(proxy.port(), "/mux").replace("GET ", "ZMUX "))) {
            header(c, 200);
            openUDP(c, 1, 101);
            openUDP(c, 2, 102);
            SocketAddress source = upload(c, 1, lab.origins[1], (byte)1);
            lab.crowded = true;
            final int count = 2000;
            for (int i = 0; i < count; i++) send(c, 4, 1, ByteBuffer.allocate(1200).putInt(i).array());
            send(c, 4, 2, (byte)2);
            Thread.sleep(300);
            lab.crowded = false;
            DatagramPacket packet = new DatagramPacket(new byte[1201], 1201);
            int arrived = 0, last = -1;
            while (last != count - 1) {
                lab.origins[1].receive(packet);
                int i = ByteBuffer.wrap(packet.getData()).getInt();
                assert packet.getLength() == 1200 && i > last && source.equals(packet.getSocketAddress());
                last = i;
                arrived++;
            }
            assert arrived < 300 : arrived + " old datagrams were kept";
            lab.origins[2].receive(packet);
            assert packet.getLength() == 1 && source.equals(packet.getSocketAddress());
            reply(lab.origins[1], source, (byte)3);
            assert receive(c, 4, 1, 1)[0] == 3; // No reset came before it.
        }
        System.out.println("Crowded UDP PASS: the oldest datagrams are lost, the flow and its source port stay");
    }

    // An app sends its data in small pieces while the network takes nothing. All
    // of it has a place, so the connection must not end.
    private static void smallPieces(Inet4Address loop) throws Exception {
        Gate gate = new Gate();
        gate.approved = true;
        try (UdpLab lab = new UdpLab(loop); ServerSocket origin = new ServerSocket();
             LocalProxy proxy = new LocalProxy(loop, 0, new SessionMeter(gate, 64), (h,p) -> { throw new AssertionError("Direct"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, lab);
             Socket c = request(proxy.port(), get(proxy.port(), "/mux").replace("GET ", "ZMUX "))) {
            origin.setReceiveBufferSize(4096);
            origin.bind(new InetSocketAddress(loop, 0));
            lab.server = (InetSocketAddress) origin.getLocalSocketAddress();
            header(c, 200);
            send(c, 1, 1, TARGET);
            receive(c, 3, 1, 0);
            try (Socket site = origin.accept()) {
                // Until the site takes no more. The phone gives credit back for what left.
                int sent = 0, waiting = 0;
                c.setSoTimeout(400);
                while (waiting < 4096) {
                    send(c, 4, 1, new byte[4096]);
                    sent += 4096;
                    waiting += 4096;
                    try { while (waiting > 0) waiting -= ByteBuffer.wrap(receive(c, 8, 1, 4)).getInt(); }
                    catch (SocketTimeoutException full) { }
                }
                for (int i = 0; i < 1500; i++) send(c, 4, 1, (byte)1);
                sent += 1500;
                try { c.getInputStream().read(); throw new AssertionError("The connection ended"); }
                catch (SocketTimeoutException expected) { }
                site.setSoTimeout(3000);
                for (int got = 0; got < sent; ) got += site.getInputStream().read(new byte[Math.min(8192, sent - got)]);
            }
        }
        System.out.println("Small pieces PASS: 1500 waiting pieces of one connection arrive");
    }

    /** The laptop may be waiting for credit, so nothing else wakes the phone to send it. */
    private static void creditLeaves(Inet4Address loop) throws Exception {
        Gate gate = new Gate();
        gate.approved = true;
        try (UdpLab lab = new UdpLab(loop); ServerSocket origin = new ServerSocket(0, 1, loop);
             LocalProxy proxy = new LocalProxy(loop, 0, new SessionMeter(gate, 64), (h,p) -> { throw new AssertionError("Direct"); },
                     false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, lab);
             Socket c = request(proxy.port(), get(proxy.port(), "/mux").replace("GET ", "ZMUX "))) {
            lab.server = (InetSocketAddress) origin.getLocalSocketAddress();
            header(c, 200);
            send(c, 1, 1, TARGET);
            receive(c, 3, 1, 0);
            try (Socket site = origin.accept()) {
                Thread reader = new Thread(() -> {
                    try { while (site.getInputStream().read(new byte[65536]) >= 0) { } } catch (IOException closed) { }
                });
                reader.setDaemon(true);
                reader.start();
                int late = 0;
                long longest = 0;
                for (int i = 0; i < 40; i++) {
                    long before = System.nanoTime();
                    // The second piece has to wait for its turn.
                    ByteBuffer two = ByteBuffer.allocate(2 * (7 + 16384));
                    for (int k = 0; k < 2; k++) two.put((byte)4).putInt(1).putShort((short)16384).position((k + 1) * (7 + 16384));
                    c.getOutputStream().write(two.array());
                    for (int left = 2 * 16384; left > 0; ) left -= ByteBuffer.wrap(receive(c, 8, 1, 4)).getInt();
                    long took = (System.nanoTime() - before) / 1_000_000;
                    longest = Math.max(longest, took);
                    if (took > 100) late++;
                }
                System.out.println("  credit came late " + late + " of 40 times, " + longest + " ms at most");
                if (late > 2) throw new AssertionError("The phone keeps the credit");
            }
        }
        System.out.println("Credit PASS: it leaves at once on a quiet connection");
    }

    /** Whoever looks at a connection must not keep it open. */
    private static void receipts(Inet4Address loop) throws Exception {
        Gate gate = new Gate() { @Override public boolean allowed(String ip) { return approved; } };
        gate.approved = true;
        AtomicInteger open = new AtomicInteger(), all = new AtomicInteger(), late = new AtomicInteger();
        UploadPace pace = new UploadPace(() -> { throw new IOException("No server"); }, socket -> {
            if (socket == null || socket.isClosed()) late.incrementAndGet();
            open.incrementAndGet();
            all.incrementAndGet();
            return new UploadPace.Receipt() {
                public long bytes() { return 0; }
                public boolean all() { return true; }
                public boolean waits() { return false; }
                public void close() { open.decrementAndGet(); }
            };
        });
        try (UdpLab lab = new UdpLab(loop); ServerSocket origin = new ServerSocket(0, 4, loop);
             LocalProxy proxy = new LocalProxy(loop, 0, new SessionMeter(gate, 64), (h,p) -> new Socket(loop, origin.getLocalPort()),
                     false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, lab)) {
            proxy.setPace(pace);
            lab.server = (InetSocketAddress) origin.getLocalSocketAddress();
            for (boolean shared : new boolean[]{true, false}) for (boolean revoke : new boolean[]{false, true}) {
                gate.approved = true;
                int before = all.get();
                try (Socket c = request(proxy.port(), shared ? get(proxy.port(), "/mux").replace("GET ", "ZMUX ")
                        : "CONNECT 1.1.1.1:443 HTTP/1.1\r\nHost: 1.1.1.1:443\r\n\r\n")) {
                    header(c, 200);
                    if (shared) {
                        send(c, 1, 1, TARGET);
                        receive(c, 3, 1, 0);
                    }
                    try (Socket site = origin.accept()) {
                        site.setSoTimeout(3000);
                        for (int i = 0; i < 24; i++) {
                            if (shared) send(c, 4, 1, new byte[16384]);
                            else c.getOutputStream().write(new byte[16384]);
                            new DataInputStream(site.getInputStream()).readFully(new byte[16384]);
                            if (shared) for (int left = 16384; left > 0; ) left -= ByteBuffer.wrap(receive(c, 8, 1, 4)).getInt();
                        }
                        if (all.get() == before) throw new AssertionError("Nobody looked");
                        long ended = System.nanoTime();
                        if (revoke) {
                            gate.approved = false;
                            proxy.disconnect(IP);
                        } else if (shared) send(c, 6, 1);
                        else c.close();
                        try { while (site.getInputStream().read() >= 0) { } } catch (SocketException reset) { }
                        long took = (System.nanoTime() - ended) / 1_000_000;
                        for (int i = 0; open.get() != 0 && i < 100; i++) Thread.sleep(5);
                        if (took > 500 || open.get() != 0) throw new AssertionError(shared + " " + revoke + ": " + took + " ms, " + open.get() + " open");
                    }
                }
            }
        }
        if (late.get() != 0) throw new AssertionError("Looked at " + late.get() + " connections after their end");
        System.out.println("Receipts PASS: a connection ends at once, also when its approval does");
    }

    public static void main(String[] args) throws Exception {
        // macOS can give a socket for both IP versions the port of an IPv4 socket
        // on this computer. The replies then go to the other one.
        System.setProperty("java.net.preferIPv4Stack", "true");
        Inet4Address loop = (Inet4Address) InetAddress.getByName(IP);
        nothingOpens(loop);
        sharedUDP(loop);
        crowdedUDP(loop);
        smallPieces(loop);
        creditLeaves(loop);
        receipts(loop);
        Gate gate = new Gate();
        SessionMeter meter = new SessionMeter(gate, 1);
        try (ServerSocket endpoint = new ServerSocket(0, 32, loop)) {
            endpoint.setSoTimeout(3000);
            MuxServer.Connector connector = new MuxServer.Connector() {
                public SocketChannel tcp(InetAddress address, int port) throws IOException {
                    dials.incrementAndGet();
                    if (!address.getHostAddress().equals("1.1.1.1")) throw new AssertionError("Unsafe IP");
                    if (port == 1) throw new IOException("EMFILE");
                    if (port != 443) throw new IOException("Refused");
                    SocketChannel c = SocketChannel.open();
                    c.configureBlocking(false);
                    c.connect(endpoint.getLocalSocketAddress());
                    return c;
                }
                public MuxServer.UdpRoute udp(InetAddress a, int p) { throw new AssertionError("Unexpected UDP"); }
            };
            try (LocalProxy proxy = new LocalProxy(loop, 0, meter, (h,p) -> { throw new AssertionError("Direct"); },
                    false, true, false, 16, null, ConnectDownloads.NONE, true, null, null, connector)) {
                int port = proxy.port();
                String mux = get(port, "/mux").replace("GET ", "ZMUX ");
                reject(port, mux, 403);
                reject(port, get(port, "/status"), 200);
                gate.approved = true;
                carrierLimits(port, mux);
                descriptorBudget();
                reject(port, get(port, "/mux"), 404);
                reject(port, mux.replace("Host: ", "Content-Length: 1\r\nHost: "), 400);
                reject(port, mux.replace(IP, "127.0.0.2"), 400);
                reject(port, mux.replace("/mux", "http://" + IP + ":" + port + "/mux"), 400);
                int wpad = proxy.startWpad(0);
                reject(wpad, get(wpad, "/mux").replace("GET ", "ZMUX "), 400);
                if (dials.get() != 0) throw new AssertionError("Handshake escaped");
                try (Socket c = request(port, get(port, "/status"))) {
                    String status = header(c, 200);
                    assert status.contains("X-ZRelay-UDP-Source: 1\r\n");
                    assert status.contains("X-ZRelay-Mux: 1\r\n") && status.contains("X-ZRelay-Capacity: 16\r\n");
                }
                try (Socket c = request(port, mux); Socket other = request(port, mux)) {
                    for (Socket peer : new Socket[]{c, other}) {
                        String response = header(peer, 200);
                        assert response.contains("X-ZRelay-UDP-Source: 1\r\n");
                        assert response.contains("X-ZRelay-Mux: 1\r\n") && response.contains("X-ZRelay-Capacity: 16\r\n");
                    }
                    send(c, 1, 1, (byte)127,(byte)0,(byte)0,(byte)1,(byte)1,(byte)1);
                    receive(c, 6, 1, 0);
                    assert dials.get() == 0;
                    send(c, 1, 2, (byte)1,(byte)1,(byte)1,(byte)1,(byte)0,(byte)1);
                    receive(c, 7, 2, 0);
                    send(c, 1, 3, (byte)1,(byte)1,(byte)1,(byte)1,(byte)0,(byte)2);
                    receive(c, 6, 3, 0);
                    Socket[] peers = new Socket[16];
                    try {
                        for (int i = 0; i < peers.length; ++i) {
                            send(c, 1, i + 4, TARGET);
                            receive(c, 3, i + 4, 0);
                            peers[i] = endpoint.accept();
                            peers[i].setSoTimeout(3000);
                        }
                        send(other, 1, 1, TARGET);
                        receive(other, 7, 1, 0);
                        assert dials.get() == 18;
                        send(c, 6, 4);
                        closed(peers[0]);
                        send(c, 1, 20, TARGET);
                        receive(c, 3, 20, 0);
                        try (Socket replacement = endpoint.accept()) {
                            replacement.setSoTimeout(3000);
                            send(c, 4, 20, (byte)9);
                            assert replacement.getInputStream().read() == 9;
                            byte[] win = receive(c, 8, 20, 4);
                            assert win[3] == 1;
                            send(c, 5, 20);
                            assert replacement.getInputStream().read() == -1;
                            replacement.getOutputStream().write(42);
                            assert receive(c, 4, 20, 1)[0] == 42;
                            replacement.shutdownOutput();
                            receive(c, 5, 20, 0);
                            assert meter.total() == 2 && meter.remaining() == 999998;
                        }
                        send(other, 1, 1, TARGET); // ID previously rejected as busy cannot be reused.
                        closed(other);
                        gate.approved = false;
                        proxy.disconnect(IP);
                        closed(c);
                        for (int i = 1; i < peers.length; ++i) closed(peers[i]);
                    } finally {
                        for (Socket s : peers) if (s != null) s.close();
                    }
                }
                gate.approved = true;
                try (Socket c = request(port, mux)) {
                    header(c, 200);
                    send(c, 1, 1, TARGET);
                    receive(c, 3, 1, 0);
                    try (Socket peer = endpoint.accept()) {
                        peer.setSoTimeout(3000);
                        send(c, 8, 1, (byte)0, (byte)0, (byte)0, (byte)1);
                        closed(c);
                        closed(peer);
                    }
                }
                assert meter.reserve(999997) == 999997;
                try (Socket c = request(port, mux)) {
                    header(c, 200);
                    send(c, 1, 1, TARGET);
                    receive(c, 3, 1, 0);
                    try (Socket peer = endpoint.accept()) {
                        peer.setSoTimeout(3000);
                        send(c, 4, 1, (byte)1, (byte)2);
                        assert peer.getInputStream().read() == 1;
                        closed(peer);
                        assert meter.exhausted() && meter.total() == 3;
                    }
                }
                reject(port, mux, 403);
            }
        }
        System.out.println("Mux PASS: approval, strict upgrade, public target, pressure, isolation, FIN, quota and revoke");
    }
}
