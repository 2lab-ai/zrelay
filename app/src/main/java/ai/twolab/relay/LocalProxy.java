package ai.twolab.relay;

import java.io.BufferedInputStream;
import java.io.BufferedReader;
import java.io.Closeable;
import java.io.EOFException;
import java.io.File;
import java.io.FileReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.Inet4Address;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.SocketTimeoutException;
import java.net.URI;
import java.net.URISyntaxException;
import java.nio.ByteBuffer;
import java.nio.channels.ServerSocketChannel;
import java.nio.channels.SocketChannel;
import java.nio.charset.StandardCharsets;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.ScheduledThreadPoolExecutor;
import java.util.concurrent.Semaphore;
import java.util.concurrent.SynchronousQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicLong;
import java.util.regex.Pattern;

/** A single Wi-Fi session. Each client connection carries one HTTP request or one approved tunnel. */
public final class LocalProxy implements Closeable {
    public enum State { PENDING, APPROVED, BLOCKED, EXPIRED, EXHAUSTED }
    public interface Gate {
        boolean local(String ip);
        default boolean local(String ip, int port) { return local(ip); }
        State status(String ip, boolean register);
        boolean allowed(String ip);
        default boolean active(String ip) { return status(ip, false) == State.APPROVED; }
        /** A web-only gate must explicitly opt in to the wider transport. */
        default boolean full(String ip) { return false; }
        /** Admit traffic, optionally holding a first web request for approval. */
        default boolean admit(String ip, boolean requireFull, boolean waitForWeb)
                throws InterruptedException {
            return (!requireFull || full(ip)) && allowed(ip);
        }
        void bytes(String ip, long up, long down);
        /** A device opens a connection to a place, or sends the first data of one that promises an answer. */
        default void asked(Object place) {}
        /** The place answered that question by opening or refusing the connection. */
        default void heard(Object place) {}
        /** The first answer of a connection took this long. */
        default void answered(long nanos) {}
        default boolean exhausted() { return false; }
        default int reserve(int n) { return n; }
        default boolean reservePacket(int n) { return reserve(n) == n; }
        default void refundPacket(int n) {}
        // Kernel forwarding cannot pre-reserve a chunk of unknown length.
        // Only an explicitly unmetered gate may opt in, for its entire lifetime.
        default boolean unmetered() { return false; }
    }

    interface Pipe extends Closeable {
        // Positive = spliced. Zero = EOF. -1 = resume from this position.
        // -(100+n) = n bytes fully drained by the rescue path, then resume.
        // -2 = broken stream, never replay possibly transmitted data.
        int move() throws IOException;
        void cancel();
    }

    interface Kernel {
        Pipe open(Socket source, Socket destination) throws IOException;
    }

    /** Resolve on the selected upstream network. Reject all nonpublic destinations before dialing. */
    public interface Dialer {
        Socket connect(String host, int port) throws IOException;
    }

    // Resolve first, then check the grant again immediately before sending.
    interface EchoResolver { Echo resolve(String host) throws IOException; }
    interface Echo { long ping() throws IOException; }
    static final class EchoReplyFailure extends IOException {}

    interface DatagramDialer {
        UdpEndpoint connect(String host, int port) throws IOException;
    }

    // Some runtimes silently discard empty writes on a connected UDP socket.
    // Pin one resolved peer explicitly in both directions on a network-bound socket.
    static final class UdpEndpoint {
        final DatagramSocket socket;
        final InetSocketAddress peer;
        UdpEndpoint(DatagramSocket socket, InetSocketAddress peer) {
            if (socket.isConnected() || peer.isUnresolved()) throw new IllegalArgumentException();
            this.socket = socket;
            this.peer = peer;
        }
    }

    /** Optional local liveness proof, shared with the UDP discovery responder. */
    public interface DiscoveryResponder {
        byte[] reply(byte[] request, String approvedIp) throws Exception;
    }

    // Forwarding capacity is shared across IPs. It never limits who can be approved.
    static final int MIN_SESSIONS = 16, DEFAULT_SESSIONS = 32768, MAX_SESSIONS = 32768;
    private static final int DIRECT_LIMIT = 192, CARRIER_LIMIT = 16, CARRIERS_PER_IP = 4;
    private static final int HEADROOM = 8;
    private static final int PIPE_LIMIT = 32;

    static final class Capacity {
        final int streams, pipes, carriers;
        Capacity(int streams, int pipes, int carriers) {
            this.streams = streams;
            this.pipes = pipes;
            this.carriers = carriers;
        }
    }

    // Snapshot the process budget once per sharing session. A late EMFILE is
    // too late for the listener to accept the laptop's next signed check.
    private static Capacity processCapacity(int requested, boolean mux, boolean splice) {
        try {
            String[] open = new File("/proc/self/fd").list();
            if (open != null) {
                try (BufferedReader limits = new BufferedReader(new FileReader("/proc/self/limits"))) {
                    return capacity(requested, mux, splice, open.length, limits);
                }
            }
        } catch (IOException | SecurityException unavailable) {
            // Some platforms do not expose procfs to applications.
        }
        return new Capacity(requested, splice ? PIPE_LIMIT : 0, mux ? CARRIER_LIMIT : 0);
    }

    static Capacity capacity(int requested, boolean mux, boolean splice, int open, BufferedReader limits)
            throws IOException {
        for (String line; (line = limits.readLine()) != null; ) {
            if (!line.startsWith("Max open files")) continue;
            String soft = line.substring("Max open files".length()).trim().split("\\s+", 2)[0];
            long limit;
            try { limit = Long.parseLong(soft); }
            catch (NumberFormatException unlimited) { break; }
            // Leave room for control workers, listeners, discovery and transient
            // descriptors. Each carrier also needs its socket and selector.
            int free = (int) Math.max(0, Math.min(Integer.MAX_VALUE, limit) - open - HEADROOM - 8);
            // Preserve the minimum direct budget even on small devices.
            int carriers = mux ? Math.min(CARRIER_LIMIT, Math.max(0, free - 2 * MIN_SESSIONS) / 4) : 0;
            free -= 4 * carriers;
            // At most a quarter of spare descriptors go to splice. Each
            // direction uses four. Direct clients also cost a second socket.
            int pipes = splice ? Math.min(PIPE_LIMIT, Math.max(0, free - 2 * MIN_SESSIONS) / 16) : 0;
            free -= 4 * pipes;
            int streams = Math.max(free / 2, free - DIRECT_LIMIT);
            return new Capacity(Math.min(requested, streams), pipes, carriers);
        }
        return new Capacity(requested, splice ? PIPE_LIMIT : 0, mux ? CARRIER_LIMIT : 0);
    }

    private static final int SMALL_BUFFER = 8192, BULK_BUFFER = 65536;
    private static final int MAX_HEADER = 32768;
    private static final int MAX_DATAGRAM = 65507;
    private static final int HEADER_SECONDS = 15;
    private static final int IDLE_SECONDS = 180;
    private static final Pattern TOKEN = Pattern.compile("[!#$%&'*+.^_`|~0-9A-Za-z-]+");
    private static final Pattern LINES = Pattern.compile("\r\n");
    private static final Pattern TARGET = Pattern.compile("[!-~]+");
    private static final Pattern LENGTH = Pattern.compile("[0-9]{1,19}");
    private static final Pattern METHODS = Pattern.compile("GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS");
    private static final Pattern DISCOVERY_PATH = Pattern.compile("/discover/[0-9a-f]{32}");

    enum Problem { OFFLINE, DNS, ADDRESS, CONNECT, DATAGRAM, ECHO, BUSY, NO_REPLY }

    static final class DialFailure extends IOException {
        private static final long serialVersionUID = 1L;
        final Problem problem;
        DialFailure(Problem problem) { super(problem.name()); this.problem = problem; }
    }

    // Counts belong to one approved address. No hosts, URLs, headers or payloads.
    static final class Progress {
        private long requests, connected, udp, icmp, replies;
        private final long[] failed = new long[Problem.values().length];
        synchronized void request() { requests++; }
        synchronized void connect() { connected++; }
        synchronized void udp() { udp++; }
        synchronized void echo() { icmp++; }
        synchronized void reply() { replies++; }
        synchronized void fail(Problem step) { failed[step.ordinal()]++; }
        synchronized String describe(boolean ko) {
            String first = (ko ? "요청 " : "Requests ") + requests + " · TCP " + connected
                    + (udp == 0 ? "" : " · UDP " + udp) + (icmp == 0 ? "" : " · ICMP " + icmp)
                    + (ko ? " · 응답 " : " · Reply ") + replies;
            if (requests == 0) return first + (ko ? "\n아직 웹 요청이 없습니다." : "\nNo web requests yet.");
            StringBuilder b = new StringBuilder(first);
            for (Problem item : Problem.values()) {
                long n = failed[item.ordinal()];
                if (n == 0) continue;
                switch (item) {
                    case OFFLINE: b.append(ko ? "\n인터넷 연결 없음 " : "\nOffline "); break;
                    case DNS: b.append("\nDNS "); break;
                    case ADDRESS: b.append(ko ? "\n허용 주소 없음 " : "\nAddress "); break;
                    case CONNECT: b.append(ko ? "\nTCP 연결 실패 " : "\nTCP fail "); break;
                    case DATAGRAM: b.append(ko ? "\nUDP 연결 실패 " : "\nUDP fail "); break;
                    case ECHO: b.append(ko ? "\nICMP 응답 실패 " : "\nICMP fail "); break;
                    case BUSY: b.append(ko ? "\n동시 연결 한도 " : "\nAt capacity "); break;
                    case NO_REPLY: b.append(ko ? "\n연결 후 응답 없음 " : "\nNo reply "); break;
                }
                b.append(n);
            }
            return b.toString();
        }
    }

    private final ConcurrentHashMap<String, Progress> counts = new ConcurrentHashMap<>();
    private final ConcurrentHashMap<String, CreditTuner> tuners = new ConcurrentHashMap<>();

    /** Applies from the next reply on. Connections, approvals and counters stay as they are. */
    void speak(boolean korean) { if (page.korean != korean) page = page(korean); }

    private RelayPage page(boolean korean) {
        return new RelayPage(server.getInetAddress().getHostAddress(), server.getLocalPort(), http, https, korean, downloads, mux != null);
    }

    String diagnostics(String ip) { return diagnostics(ip, page.korean); }

    private String diagnostics(String ip, boolean korean) {
        Progress current = counts.get(ip);
        return (current == null ? new Progress() : current).describe(korean);
    }

    static final int SWITCH_AT = 32768;
    private final Kernel kernel;
    private final AtomicLong kernelBytes = new AtomicLong();
    private final AtomicLong fallbacks = new AtomicLong();
    // At most 128 extra FDs (one pipe and two socket duplicates per direction).
    private final Semaphore pipes;

    long kernelBytes() { return kernelBytes.get(); }
    long fallbacks() { return fallbacks.get(); }
    boolean kernelEnabled() { return kernel != null; }

    private final Gate gate;
    private final Dialer dialer;
    private final DatagramDialer udpDialer;
    private final EchoResolver echo;
    private final Semaphore probes = new Semaphore(4);
    private final ServerSocket server;
    private final Thread listener;
    private ServerSocket wpadServer;
    private Thread wpadListener;
    private final Semaphore wpadSlots = new Semaphore(2);
    private final String localAuthority;
    // One object holds every text. A reply reads it once, so it never mixes two languages.
    private volatile RelayPage page;
    private final ConnectDownloads downloads;
    private final Semaphore downloadSlots = new Semaphore(4);
    private final byte[] pac;
    interface MacResponder {
        // A null credential requests a nonce. Null replies fail closed.
        String respond(String ip, String credential);
        default String request(String ip,String path,String credential){
            if(credential==null||"/mac-login".equals(path))return respond(ip,credential);
            return null;
        }
    }
    private volatile MacResponder mac;
    void setMacResponder(MacResponder responder) { if (extended) mac = responder; }
    private volatile DiscoveryResponder discovery;
    private final boolean http, https, extended;
    private final Set<Session> sessions = ConcurrentHashMap.newKeySet();
    private final ThreadPoolExecutor workers, uploads;
    private final Semaphore forwards, direct;
    private final String[] carriers;
    private final MuxServer.Connector mux;
    private final String muxHeaders;
    private volatile UploadPace pace = new UploadPace(null);
    private final byte[] established;
    private static final byte[] WEB_ESTABLISHED = latin("HTTP/1.1 200 Connection Established\r\n\r\n");
    // At most 4 MiB in large copy buffers. A busy relay still moves data in 8 KiB chunks.
    private final Semaphore bulk = new Semaphore(64);
    private final boolean unmetered;
    private final ScheduledThreadPoolExecutor timer =
            new ScheduledThreadPoolExecutor(1, r -> thread(r, "zRelay-timer"));
    private ScheduledFuture<?> alarm;
    private long alarmAt, alarmId;

    public LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer) throws IOException {
        this(bind, port, gate, dialer, true, true);
    }

    public LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer, boolean http, boolean https)
            throws IOException {
        this(bind, port, gate, dialer, http, https, false);
    }

    public LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer, boolean http, boolean https,
            boolean korean) throws IOException {
        this(bind, port, gate, dialer, http, https, korean, DEFAULT_SESSIONS);
    }

    public LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer, boolean http, boolean https,
            boolean korean, int maxSessions) throws IOException {
        this(bind, port, gate, dialer, http, https, korean, maxSessions, null);
    }

    LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer, boolean http, boolean https,
            boolean korean, int maxSessions, Kernel kernel) throws IOException {
        this(bind, port, gate, dialer, http, https, korean, maxSessions, kernel, ConnectDownloads.NONE);
    }

    LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer, boolean http, boolean https,
            boolean korean, int maxSessions, Kernel kernel, ConnectDownloads downloads) throws IOException {
        this(bind, port, gate, dialer, http, https, korean, maxSessions, kernel, downloads, false, null, null);
    }

    LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer, boolean http, boolean https,
            boolean korean, int maxSessions, Kernel kernel, ConnectDownloads downloads,
            boolean extended, DatagramDialer udpDialer, EchoResolver echo) throws IOException {
        this(bind, port, gate, dialer, http, https, korean, maxSessions, kernel, downloads,
                extended, udpDialer, echo, null);
    }

    LocalProxy(Inet4Address bind, int port, Gate gate, Dialer dialer, boolean http, boolean https,
            boolean korean, int maxSessions, Kernel kernel, ConnectDownloads downloads,
            boolean extended, DatagramDialer udpDialer, EchoResolver echo, MuxServer.Connector connector)
            throws IOException {
        mux = extended ? connector : null;
        this.echo = echo;
        this.udpDialer = udpDialer;
        this.extended = extended;
        if (maxSessions < MIN_SESSIONS || maxSessions > MAX_SESSIONS)
            throw new IllegalArgumentException("Invalid forwarding capacity");
        if (!http && !https) throw new IllegalArgumentException("Enable at least one protocol");
        if (bind == null || bind.isAnyLocalAddress() || bind.isMulticastAddress()
                || "255.255.255.255".equals(bind.getHostAddress()) || gate == null || dialer == null) {
            throw new IllegalArgumentException("A unicast bind address and both callbacks are required");
        }
        this.gate = gate;
        unmetered = gate.unmetered();
        this.kernel = unmetered ? kernel : null;
        this.dialer = dialer;
        this.http = http;
        this.https = https;
        this.downloads = downloads;
        Capacity capacity = processCapacity(maxSessions, mux != null, this.kernel != null);
        if (capacity.streams < MIN_SESSIONS || (mux != null && capacity.carriers == 0))
            throw new IOException("Too few file descriptors for relay and local status");
        carriers = new String[capacity.carriers];
        muxHeaders = "X-ZRelay-Mux: 1\r\nX-ZRelay-UDP-Source: 1\r\nX-ZRelay-Window: 1\r\n"
                + "X-ZRelay-Capacity: " + capacity.streams + "\r\n";
        pipes = new Semaphore(capacity.pipes);
        forwards = new Semaphore(capacity.streams);
        int ordinary = Math.min(capacity.streams, DIRECT_LIMIT);
        direct = new Semaphore(ordinary);
        // Advertise the direct ceiling independently of multiplexing.
        established = latin("HTTP/1.1 200 Connection Established\r\n"
                + (extended ? "X-ZRelay-Capacity: " + ordinary + "\r\n" : "") + "\r\n");
        // Local setup and signed checks can run at full forwarding capacity. A closed
        // tunnel's upload worker may still be exiting when a new one takes its place.
        int clients = ordinary + HEADROOM + carriers.length;
        workers = pool("zRelay-client", clients);
        uploads = pool("zRelay-up", ordinary + HEADROOM);
        server = mux == null ? new ServerSocket() : ServerSocketChannel.open().socket();
        listener = thread(() -> accept(server), "zRelay-listener");
        try {
            server.bind(new InetSocketAddress(bind, port), clients);
            localAuthority = bind.getHostAddress() + ":" + server.getLocalPort();
            page = page(korean);
            pac = page.pac().getBytes(StandardCharsets.UTF_8);
            timer.setRemoveOnCancelPolicy(true);
            listener.start();
        } catch (IOException | RuntimeException e) {
            close();
            throw e;
        }
    }

    // Check both limits atomically. No per-address state survives the carrier.
    private int acquireCarrier(String ip) {
        synchronized (carriers) {
            int slot = -1, owned = 0;
            for (int i = 0; i < carriers.length; i++) {
                if (carriers[i] == null) slot = i;
                else if (ip.equals(carriers[i]) && ++owned >= CARRIERS_PER_IP) return -1;
            }
            if (slot >= 0) carriers[slot] = ip;
            return slot;
        }
    }

    private static Thread thread(Runnable job, String name) {
        // A size hint for runtimes that honor it. All worker paths are iterative.
        Thread t = new Thread(null, job, name, 256 * 1024L);
        t.setDaemon(true);
        return t;
    }

    // One alarm per relay. Traffic only extends volatile deadlines. A new client
    // can bring the alarm forward while the previous sweep is still running.
    private void arm(long deadline) {
        synchronized (timer) {
            if (server.isClosed() || sessions.isEmpty()) return;
            if (alarm != null) {
                if (deadline - alarmAt >= 0) return;
                alarm.cancel(false);
            }
            long id = ++alarmId;
            alarmAt = deadline;
            alarm = timer.schedule(() -> sweep(id), deadline - System.nanoTime(), TimeUnit.NANOSECONDS);
        }
    }

    private void sweep(long id) {
        synchronized (timer) {
            if (alarm == null || alarmId != id || server.isClosed()) return;
            alarm = null;
        }
        // Never hold the timer lock when closing a socket or calling the gate.
        long now = System.nanoTime();
        long next = now + TimeUnit.SECONDS.toNanos(unmetered ? IDLE_SECONDS : 1);
        for (Session s : sessions) {
            long deadline = s.deadline;
            if (now - deadline >= 0 || (!unmetered && (s.remote != null || s.udp != null) && gate.exhausted()))
                s.close();
            else if (deadline - next < 0) next = deadline;
        }
        arm(next);
    }

    private static ThreadPoolExecutor pool(String name, int capacity) {
        return new ThreadPoolExecutor(0, capacity, 15, TimeUnit.SECONDS,
                new SynchronousQueue<>(), r -> thread(r, name));
    }

    public int port() { return server.getLocalPort(); }

    public boolean isListening() { return !server.isClosed() && listener.isAlive(); }

    /** Set it before the first client connects. Without it uploads have no limit. */
    void setPace(UploadPace pace) { this.pace = pace; }

    public void setDiscoveryResponder(DiscoveryResponder responder) { discovery = responder; }

    // On the private Wi-Fi interface only. Android can reserve TCP 80 or deny
    // the bind. In either case Connect and the explicit PAC URL stay available.
    synchronized boolean wpadListening() {
        return wpadServer != null && !wpadServer.isClosed();
    }

    synchronized int startWpad(int port) {
        if (server.isClosed()) return -1;
        if (wpadListening()) return wpadServer.getLocalPort();
        if (!server.getInetAddress().isSiteLocalAddress() && !server.getInetAddress().isLoopbackAddress())
            return -1;
        try {
            wpadServer = new ServerSocket(port, 4, server.getInetAddress());
            ServerSocket source = wpadServer;
            wpadListener = thread(() -> accept(source), "zRelay-WPAD");
            wpadListener.start();
            return source.getLocalPort();
        } catch (IOException | SecurityException unavailable) {
            quietly(wpadServer);
            return -1;
        }
    }

    private void accept(ServerSocket source) {
        int wpadPort = source == server ? 0 : source.getLocalPort();
        try {
            while (!source.isClosed()) {
                Socket client;
                try { client = source.accept(); }
                catch (IOException failed) {
                    if (source.isClosed() || !MuxServer.resourcePressure(failed)) throw failed;
                    // Keep serving established streams and recover when a descriptor is released.
                    try { Thread.sleep(100); }
                    catch (InterruptedException interrupted) { Thread.currentThread().interrupt(); return; }
                    continue;
                }
                if (wpadPort != 0 && !wpadSlots.tryAcquire()) {
                    quietly(client);
                    continue;
                }
                Session s = new Session(client, wpadPort);
                sessions.add(s);
                if (server.isClosed() || source.isClosed()) s.close();
                else try {
                    arm(unmetered ? s.deadline : System.nanoTime() + TimeUnit.SECONDS.toNanos(1));
                    workers.execute(s);
                } catch (RejectedExecutionException busy) {
                    s.close();
                }
            }
        } catch (IOException failed) {
            if (source != server) quietly(source);
            else if (!server.isClosed()) close();
        }
    }

    /** The caller revokes permission in Gate first, then closes that peer's active sockets. */
    public void disconnect(String ip) {
        counts.remove(ip);
        tuners.remove(ip);
        for (Session s : sessions) if (s.ip.equals(ip)) s.close();
    }

    @Override public void close() {
        pace.close();
        discovery = null;
        mac = null;
        Thread wpad;
        synchronized (this) {
            quietly(server);
            quietly(wpadServer);
            wpad = wpadListener;
        }
        // On some runtimes the listening descriptor survives until accept() unwinds.
        // Drain that race before returning the port to the next sharing session.
        for (Thread accepting : new Thread[] {listener, wpad}) {
            if (accepting == null || Thread.currentThread() == accepting) continue;
            try { accepting.join(250); }
            catch (InterruptedException ex) { Thread.currentThread().interrupt(); }
        }
        for (Session s : sessions) s.close();
        workers.shutdownNow();
        uploads.shutdownNow();
        synchronized (timer) {
            alarm = null;
            timer.shutdownNow();
        }
        counts.clear();
        tuners.clear();
    }

    private static void quietly(Closeable c) {
        if (c != null) try { c.close(); } catch (IOException ignored) { }
    }

    private final class Session implements Runnable, Closeable {
        final Socket client;
        final int wpadPort;
        final String ip;
        volatile Socket remote;
        volatile UploadPace.Upload upload;
        volatile DatagramSocket udp;
        private volatile MuxServer carrier;
        volatile long deadline;
        boolean committed, replied;
        volatile boolean sent;
        private volatile long asked; // when the first data left
        private volatile String place; // where it goes
        Progress progress;
        // The worker owns the duplicate descriptors until it leaves move(). Close
        // wakes blocked syscalls with shutdown, without recycling an in-use FD.
        private Pipe upPipe, downPipe;
        private RelayPage words = page;
        private volatile boolean stopping;

        Session(Socket client, int wpadPort) {
            this.client = client;
            this.wpadPort = wpadPort;
            deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(wpadPort == 0 ? HEADER_SECONDS : 3);
            ip = client.getInetAddress().getHostAddress();
        }

        void touch() { deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(IDLE_SECONDS); }

        @Override public synchronized void close() {
            pace.forget(upload); // It holds the connection open.
            if (!stopping) {
                stopping = true;
                if (wpadPort != 0) wpadSlots.release();
                if (upPipe != null) upPipe.cancel();
                if (downPipe != null) downPipe.cancel();
            }
            quietly(carrier);
            quietly(client);
            quietly(remote);
            quietly(udp);
            if (sessions.remove(this) && sessions.isEmpty()) {
                synchronized (timer) {
                    if (alarm != null && sessions.isEmpty()) {
                        alarm.cancel(false);
                        alarm = null;
                    }
                }
            }
        }

        @Override public void run() {
            boolean forwarding = false, ordinary = false;
            try {
                if (!gate.local(ip, client.getPort())) return;
                client.setTcpNoDelay(true);
                ClientStream in = new ClientStream(client.getInputStream());
                Request req = parse(in.readHeader(), localAuthority, wpadPort, extended);
                // Admission may have paused while this peer was sending the header.
                if (!gate.local(ip, client.getPort())) return;
                if (req.mux) {
                    multiplex(in);
                    return;
                }
                if (req.localPath != null) {
                    serveLocal(req);
                    return;
                }
                boolean enabled = req.tunnel ? extended || https : http;
                if (req.udp) enabled = extended && udpDialer != null;
                if (req.ping) enabled = extended && echo != null;
                // WEB accepts parsed HTTP on 80 and CONNECT on 443 only. Extended
                // TCP must not override a guest's disabled HTTPS setting.
                boolean requireFull = req.tunnel && (req.udp || req.ping || req.port != 443 || !https);
                if (!enabled) {
                    if (req.udp || req.ping) reply("403 Forbidden", "This protocol is disabled on the phone.",
                            "휴대폰에서 이 연결 방식을 꺼 두었습니다.");
                    else switchedOff(req.tunnel ? "HTTPS" : "HTTP");
                    return;
                }
                if (client.isClosed()) return;
                if (gate.exhausted()) {
                    limitReached("403 Forbidden");
                    return;
                }
                if (!gate.admit(ip, requireFull, !requireFull && req.canWait)) {
                    if (stopping || !gate.local(ip, client.getPort())) return;
                    State status = state(false);
                    if (status == State.BLOCKED)
                        explain("403 Forbidden", "Approval", "승인", "This device (" + ip + ") is blocked.",
                                "이 기기(" + ip + ")가 차단됐어요.",
                                "Unblock this IP on the sharing phone, then allow it.",
                                "공유하는 휴대폰에서 이 IP의 차단을 해제하고 승인하세요.");
                    else if (status == State.EXHAUSTED) limitReached("403 Forbidden");
                    else if (!https && req.tunnel && req.port == 443 && !req.udp) switchedOff("HTTPS");
                    else if (requireFull)
                        explain("403 Forbidden", "Approval", "승인", "This device may use the web only.",
                                "이 기기는 웹만 쓸 수 있어요.",
                                "On a laptop, connect with zRelay Connect and allow all apps.",
                                "노트북에서는 zRelay Connect로 연결하고 모든 앱을 승인하세요.");
                    else explain("403 Forbidden", "Approval", "승인", "This device (" + ip + ") is waiting.",
                                "이 기기(" + ip + ")가 기다리고 있어요.",
                                "Allow the same IP on the sharing phone, then retry.",
                                "공유하는 휴대폰에서 같은 IP를 승인하고 다시 시도하세요.",
                                "http://" + localAuthority + "/guest");
                    return;
                }
                if (client.isClosed() || server.isClosed() || state(false) != State.APPROVED
                        || (requireFull && !gate.full(ip))) return;
                progress = counts.computeIfAbsent(ip, k -> new Progress());
                progress.request();
                ordinary = direct.tryAcquire();
                forwarding = ordinary && forwards.tryAcquire();
                if (!forwarding) {
                    progress.fail(Problem.BUSY);
                    explain("503 Service Unavailable", "Sharing phone", "공유하는 휴대폰",
                            "All connections are in use.", "동시 연결이 가득 찼어요.",
                            "Close some tabs, then retry.", "탭을 몇 개 닫고 다시 시도하세요.");
                    return;
                }
                touch();
                try {
                    if (req.ping) {
                        relayEcho(req.host);
                        return;
                    }
                    if (req.udp) {
                        relayUdp(req, in, udpDialer);
                        return;
                    }
                    gate.asked(place = req.host);
                    remote = dialer.connect(req.host, req.port);
                    gate.heard(place);
                    progress.connect();
                } catch (IOException | RuntimeException ex) {
                    progress.fail(ex instanceof DialFailure ? ((DialFailure)ex).problem
                            : ex instanceof java.net.UnknownHostException ? Problem.DNS
                            : req.ping ? Problem.ECHO : req.udp ? Problem.DATAGRAM : Problem.CONNECT);
                    throw ex;
                }
                // Revocation can race DNS and connect. No traffic may survive that race.
                if (client.isClosed() || gate.exhausted() || !gate.admit(ip, requireFull, false)) return;
                OutputStream out = remote.getOutputStream();
                OutputStream back = req.tunnel ? duplexOutput(client) : client.getOutputStream();
                if (req.tunnel) {
                    committed = true;
                    back.write(gate.full(ip) ? established : WEB_ESTABLISHED);
                    CountDownLatch uploaded = new CountDownLatch(1);
                    uploads.execute(() -> {
                        try {
                            pump(in, out, true, -1);
                            remote.shutdownOutput();
                        } catch (IOException | RuntimeException failed) {
                            close();
                        } finally {
                            uploaded.countDown();
                        }
                    });
                    pump(remote.getInputStream(), back, false, -1);
                    // A FIN ends one direction only. The idle timer, quota and
                    // revocation still close both sockets and cancel any splice.
                    if (!stopping && !gate.exhausted()) {
                        client.shutdownOutput();
                        uploaded.await();
                    }
                } else {
                    if (gate.reserve(req.header.length) != req.header.length) {
                        limitReached("403 Forbidden");
                        return;
                    }
                    out.write(req.header);
                    first(place);
                    gate.bytes(ip, req.header.length, 0);
                    if (gate.exhausted()) return;
                    pump(in, out, true, req.length);
                    pump(remote.getInputStream(), back, false, -1);
                    if (!committed) explain("502 Bad Gateway", "Website", "웹사이트",
                            "The site closed the connection without a reply.", "사이트가 응답 없이 연결을 끊었어요.",
                            "Retry or open another site.", "다시 시도하거나 다른 사이트를 여세요.");
                }
            } catch (InterruptedException stopped) {
                Thread.currentThread().interrupt();
            } catch (BadRequest invalid) {
                explain("400 Bad Request", "Request", "요청", "zRelay cannot read this address or port.",
                        "zRelay가 처리할 수 없는 주소나 포트예요.",
                        "Open an HTTP address on port 80 or an HTTPS address on port 443.",
                        "80번 포트의 HTTP 주소나 443번 포트의 HTTPS 주소를 여세요.");
            } catch (IOException | RuntimeException failed) {
                if (!committed) {
                    if (gate.exhausted()) limitReached("502 Bad Gateway");
                    else unreachable(failed);
                }
            } finally {
                close();
                if (ordinary) direct.release();
                if (forwarding) {
                    if (sent && !replied && !gate.exhausted()) progress.fail(Problem.NO_REPLY);
                    forwards.release();
                }
            }
        }

        private void relayEcho(String host) throws IOException {
            if (!probes.tryAcquire()) {
                progress.fail(Problem.BUSY);
                reply("503 Service Unavailable", "ICMP busy", "다른 ping 요청이 진행 중입니다.");
                return;
            }
            final int size = 24; // Echo header, sequence and random payload (echo.c).
            try {
                Echo target = echo.resolve(host);
                if (stopping || !fullApproval()) return;
                if (!gate.reservePacket(2 * size)) {
                    reply("403 Forbidden", "The data limit is used up.", "데이터 한도를 모두 썼습니다.");
                    return;
                }
                if (stopping || !gate.full(ip)) {
                    gate.refundPacket(2 * size);
                    return;
                }
                long us;
                try {
                    us = target.ping();
                } catch (SocketTimeoutException | EchoReplyFailure failure) {
                    gate.refundPacket(size);
                    gate.bytes(ip, size, 0);
                    progress.echo();
                    if (failure instanceof EchoReplyFailure) throw failure;
                    progress.fail(Problem.NO_REPLY);
                    if (!stopping) reply("504 Gateway Timeout", "ICMP timeout", "ICMP 응답 시간이 초과됐습니다.");
                    return;
                } catch (IOException | RuntimeException denied) {
                    gate.refundPacket(2 * size);
                    throw denied;
                }
                gate.bytes(ip, size, size);
                progress.echo();
                if (us < 0 || us >= 2_000_000L) throw new IOException("Invalid ICMP round trip");
                if (stopping || !gate.full(ip)) return;
                committed = true;
                client.getOutputStream().write(latin("HTTP/1.1 200 OK\r\nX-ZRelay-RTT-Us: " + us
                        + "\r\nContent-Length: 0\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n"));
                progress.reply();
            } finally {
                probes.release();
            }
        }

        private void first(Object place) {
            if (sent) return;
            asked = System.nanoTime();
            sent = true;
            if (place != null) gate.asked(place); // Other datagrams promise no answer.
        }

        private void reply() {
            if (replied) return;
            replied = true;
            progress.reply();
            if (sent) gate.answered(System.nanoTime() - asked);
        }

        private boolean admitPacket(int size) {
            return !stopping && gate.full(ip) && !gate.exhausted() && gate.reservePacket(size);
        }

        private void relayUdp(Request req, ClientStream in, DatagramDialer dialer) throws IOException {
            UdpEndpoint target = dialer.connect(req.host, req.port);
            udp = target.socket;
            // close() may have run while the network or DNS was being selected.
            if (stopping || !fullApproval()) return;
            progress.udp();
            OutputStream back = duplexOutput(client);
            committed = true;
            UploadPace.Flow flow = pace.new Flow();
            try {
                back.write(established);
                uploads.execute(() -> {
                    try {
                        DatagramPacket packet = new DatagramPacket(in.buffer(), 0, target.peer);
                        while (!stopping) {
                            int n = in.readDatagram(packet);
                            if (!flow.admit(n)) {
                                touch();
                                continue;
                            }
                            if (!admitPacket(n)) return;
                            try {
                                udp.send(packet);
                            } catch (IOException | RuntimeException failed) {
                                // A failed UDP send cannot have written a partial datagram.
                                gate.refundPacket(n);
                                return;
                            }
                            first(null);
                            pace.left(pace.now(), n, UploadPace.DATAGRAMS);
                            gate.bytes(ip, n, 0);
                            touch();
                            if (gate.exhausted()) return;
                        }
                    } catch (IOException | RuntimeException closed) {
                        // EOF, a partial frame or a failed send ends this association.
                    } finally {
                        flow.end();
                        close();
                    }
                });
                // Keep two bytes for the length and one extra to detect oversized IPv6 payloads.
                byte[] frame = new byte[MAX_DATAGRAM + 3];
                DatagramPacket received = new DatagramPacket(frame, 2, MAX_DATAGRAM + 1);
                while (!stopping) {
                    received.setLength(MAX_DATAGRAM + 1);
                    udp.receive(received);
                    int n = received.getLength();
                    if (n > MAX_DATAGRAM || received.getPort() != target.peer.getPort()
                            || !target.peer.getAddress().equals(received.getAddress())) continue;
                    if (!admitPacket(n)) return;
                    frame[0] = (byte)(n >>> 8);
                    frame[1] = (byte)n;
                    back.write(frame, 0, n + 2);
                    reply();
                    gate.bytes(ip, 0, n);
                    touch();
                    if (gate.exhausted()) return;
                }
            } catch (IOException closed) {
                // Disconnect, idle timeout and quota exhaustion wake the receiving worker.
            }
        }

        private synchronized Pipe startPipe(boolean up) throws IOException {
            if (stopping || client.isClosed() || remote.isClosed()) return null;
            Pipe p = up ? kernel.open(client, remote) : kernel.open(remote, client);
            if (up) upPipe = p; else downPipe = p;
            return p;
        }

        // Returns true only after EOF. Before this runs the Java pump has already
        // forwarded the header tail and first 32 KiB, including any TLS handshake.
        private boolean transferBulk(boolean up) throws IOException {
            if (!pipes.tryAcquire()) return false;
            Pipe p = null;
            try {
                try {
                    p = startPipe(up);
                } catch (IOException | RuntimeException | LinkageError unavailable) {
                    fallbacks.incrementAndGet();
                    return false; // no input consumed
                }
                if (p == null) {
                    if (stopping) throw new EOFException();
                    fallbacks.incrementAndGet();
                    return false;
                }
                while (!stopping) {
                    int moved = p.move();
                    if (moved == 0) return true;
                    if (moved == -1) {
                        fallbacks.incrementAndGet();
                        return false;
                    }
                    boolean rescued = moved < -100 && moved >= -(100 + BULK_BUFFER);
                    if (!rescued && (moved < 0 || moved > BULK_BUFFER)) throw new IOException("Relay closed");
                    int n = rescued ? -moved - 100 : moved;
                    touch();
                    gate.bytes(ip, up ? n : 0, up ? 0 : n);
                    if (rescued) {
                        fallbacks.incrementAndGet();
                        return false;
                    }
                    kernelBytes.addAndGet(n);
                }
                throw new EOFException();
            } finally {
                synchronized (this) {
                    if (up) upPipe = null; else downPipe = null;
                    if (p != null) quietly(p);
                }
                pipes.release();
            }
        }

        private void pump(InputStream in, OutputStream out, boolean up, long remaining) throws IOException {
            if (remaining == 0) return;
            // After parsing, ClientStream is owned solely by this pump. Drain any
            // bytes that arrived with the headers before reading the underlying socket.
            // Reuse that array instead of retaining two per upload. Never write past
            // the declared body length, even if a peer has pipelined another request.
            ClientStream incoming = up ? (ClientStream)in : null;
            byte[] buffer = incoming == null ? new byte[SMALL_BUFFER] : incoming.buffer();
            int pending = incoming == null ? 0 : incoming.pending();
            if (incoming != null) in = incoming.socketInput();
            boolean large = false;
            // Never splice a bounded HTTP request body or bytes beyond Content-Length.
            // Nor an upload, which has to follow the speed of the mobile network.
            int beforeKernel = kernel != null && remaining < 0 && !up ? SWITCH_AT : 0;
            long uploaded = 0, latest = 0;
            if (up) upload = new UploadPace.Upload(remote);
            try {
                while (remaining != 0) {
                    int offset = pending == 0 ? 0 : incoming.start();
                    int size = pending == 0 ? buffer.length : pending;
                    if (remaining >= 0 && remaining < size) size = (int) remaining;
                    int n = pending > 0 ? size : in.read(buffer, 0, size);
                    pending = 0;
                    if (n < 0) {
                        if (remaining > 0) throw new EOFException();
                        break;
                    }
                    int grant = gate.reserve(n);
                    if (grant <= 0 || grant > n) throw new EOFException();
                    n = grant;
                    // A peer can reset the connection as soon as its first byte
                    // arrives, before write() returns on this thread. Publish the
                    // attempt first, but account for bytes only after success.
                    if (!up) {
                        committed = true;
                        out.write(buffer, offset, n);
                        reply();
                    } else {
                        first(place);
                        // A connection that was quiet does not have to wait for its next request.
                        long now = System.nanoTime();
                        if (now - latest > TimeUnit.SECONDS.toNanos(1)) uploaded = 0;
                        // A large piece at once would be a line of its own.
                        for (int done = 0, part; done < n; done += part) {
                            part = Math.min(n - done, UploadPace.TURN);
                            pace.pass(uploaded, part);
                            uploaded += part;
                            out.write(buffer, offset + done, part);
                            pace.left(pace.now(), part, upload);
                        }
                        latest = System.nanoTime();
                    }
                    touch();
                    gate.bytes(ip, up ? n : 0, up ? 0 : n);
                    if (gate.exhausted()) return;
                    if (remaining > 0) remaining -= n;
                    if (beforeKernel > 0) {
                        beforeKernel -= n;
                        if (beforeKernel > 0) continue;
                        if (transferBulk(up)) return;
                        if (stopping) throw new EOFException();
                    }
                    if (!large && n >= SMALL_BUFFER && (remaining < 0 || remaining > SMALL_BUFFER)
                            && bulk.tryAcquire()) {
                        large = true;
                        buffer = new byte[BULK_BUFFER];
                    }
                }
            } finally {
                if (up) pace.forget(upload);
                if (large) bulk.release();
            }
        }

        private void reply(String status, String message) { reply(status, message, message); }

        private void reply(String status, String message, String messageKo) {
            words = page;
            say(status, words.korean ? messageKo : message);
        }

        private void say(String status, String message) {
            send(status, "text/plain; charset=utf-8", "zRelay\n\n" + message + "\n", false);
        }

        // For a person reading an error in the browser: where it stopped, what happened, one action.
        private void explain(String status, String hop, String hopKo, String what, String whatKo,
                String next, String nextKo, String... more) {
            words = page;
            boolean korean = words.korean;
            StringBuilder text = new StringBuilder(korean ? hopKo : hop).append("\n")
                    .append(korean ? whatKo : what).append("\n\n→ ").append(korean ? nextKo : next);
            for (String line : more) text.append("\n  ").append(line);
            say(status, text.toString());
        }

        private void switchedOff(String protocol) {
            explain("403 Forbidden", "Sharing phone", "공유하는 휴대폰",
                    protocol + " is off.", protocol + "가 꺼져 있어요.",
                    "Turn it on in zRelay settings there, then share again.",
                    "그 휴대폰의 zRelay 설정에서 켜고 다시 공유하세요.");
        }

        private void limitReached(String status) {
            explain(status, "Sharing phone", "공유하는 휴대폰", "The data limit is used up.", "데이터 한도를 다 썼어요.",
                    "Raise the limit in zRelay there.", "그 휴대폰의 zRelay에서 한도를 늘리세요.");
        }

        private void unreachable(Exception failed) {
            Problem step = failed instanceof DialFailure ? ((DialFailure)failed).problem
                    : failed instanceof java.net.UnknownHostException ? Problem.DNS : Problem.CONNECT;
            if (step == Problem.OFFLINE)
                explain("502 Bad Gateway", "Mobile data", "모바일 데이터", "The sharing phone has no internet.",
                        "공유하는 휴대폰에 인터넷이 없어요.", "Turn on mobile data on that phone, then retry.",
                        "그 휴대폰의 모바일 데이터를 켜고 다시 시도하세요.");
            else if (step == Problem.DNS)
                explain("502 Bad Gateway", "Website address", "웹사이트 주소", "The sharing phone could not find this site.",
                        "공유하는 휴대폰이 이 사이트를 찾지 못했어요.", "Check the spelling, or mobile data on that phone if every site fails.",
                        "주소를 확인하고, 모든 사이트가 안 열리면 그 휴대폰의 모바일 데이터를 확인하세요.");
            else if (step == Problem.ADDRESS)
                explain("502 Bad Gateway", "Website address", "웹사이트 주소", "This address is not on the public internet.",
                        "공개된 인터넷 주소가 아니에요.", "Check the address.", "주소를 확인하세요.");
            else explain("502 Bad Gateway", "Website", "웹사이트", "The site did not answer.", "사이트가 응답하지 않아요.",
                        "Retry, or check mobile data on the sharing phone if every site fails.",
                        "다시 시도하고, 모든 사이트가 안 열리면 공유하는 휴대폰의 모바일 데이터를 확인하세요.");
        }

        private State state(boolean register) {
            State current = gate.status(ip, register);
            return gate.exhausted() ? State.EXHAUSTED : current;
        }

        private boolean fullApproval() { return state(false) == State.APPROVED && gate.full(ip); }

        private void multiplex(ClientStream in) throws IOException {
            if (mux == null || !fullApproval()) {
                reply("403 Forbidden", "All apps access required");
                return;
            }
            int slot = acquireCarrier(ip);
            if (slot < 0) {
                reply("503 Service Unavailable", "All carriers in use");
                return;
            }
            try {
                progress = counts.computeIfAbsent(ip, k -> new Progress());
                if (stopping || !fullApproval()) return;
                committed = true;
                client.getOutputStream().write(latin("HTTP/1.1 200 OK\r\n" + muxHeaders + "\r\n"));
                touch();
                carrier = new MuxServer(client, mux, gate, ip, forwards, progress, pace,
                        tuners.computeIfAbsent(ip, k -> new CreditTuner()), this::touch);
                carrier.run(in.buffer(), in.start(), in.pending());
            } finally {
                synchronized (carriers) { carriers[slot] = null; }
            }
        }

        private void serveLocal(Request req) {
            // Only direct origin-form GETs with an exact Host may reach the signer.
            // Liveness probes do not register, approve or refresh a client.
            DiscoveryResponder responder = discovery;
            if (responder != null && req.originGet && DISCOVERY_PATH.matcher(req.localPath).matches()) {
                // Only the socket peer may receive its own approval proof. Never
                // register a device or extend its idle grant for a health check.
                if (req.checkApproval && !fullApproval()) {
                    send("403 Forbidden", "text/plain; charset=us-ascii", "blocked", false);
                    return;
                }
                byte[] proof;
                try {
                    String nonce = req.localPath.substring("/discover/".length());
                    proof = responder.reply(("ZR1 " + nonce).getBytes(StandardCharsets.US_ASCII),
                            req.checkApproval ? ip : null);
                } catch (Exception unavailable) {
                    proof = null;
                }
                if (req.checkApproval && !fullApproval()) {
                    send("403 Forbidden", "text/plain; charset=us-ascii", "blocked", false);
                } else if (proof == null || responder != discovery) {
                    send("503 Service Unavailable", "text/plain; charset=us-ascii", "zRelay", false);
                } else {
                    sendBytes("200 OK", "text/plain; charset=us-ascii", proof, false);
                }
                return;
            }
            if (req.login != null || (req.originGet && "/mac-challenge".equals(req.localPath))) {
                MacResponder handler = mac;
                boolean bound = req.login != null && !"/mac-login".equals(req.localPath);
                String result = handler == null || gate.exhausted() ? null : handler.request(ip, req.localPath, req.login);
                if (gate.exhausted() && handler != null) {
                    send("507 Insufficient Storage", "text/plain; charset=us-ascii", "exhausted", false);
                } else if (bound && (handler == null || handler != mac)) {
                    send("503 Service Unavailable", "text/plain; charset=us-ascii", "unavailable", false);
                } else if (result == null && bound && state(false) != State.BLOCKED) {
                    send("409 Conflict", "text/plain; charset=us-ascii", "unverified", false);
                } else if (result == null || handler != mac) {
                    send("403 Forbidden", "text/plain; charset=us-ascii", "blocked", false);
                } else if ("limited".equals(result)) {
                    send("429 Too Many Requests", "text/plain; charset=us-ascii", "limited", false);
                } else if ("expired".equals(result)) {
                    send("410 Gone", "text/plain; charset=us-ascii", "expired", false);
                } else {
                    send("200 OK", "text/plain; charset=us-ascii", result, false);
                }
                return;
            }
            words = page;
            switch (req.localPath) {
                case "/wpad.dat":
                case "/proxy.pac":
                    sendBytes("200 OK", "application/x-ns-proxy-autoconfig", pac, req.head);
                    break;
                case "/diagnostics":
                    if (state(false) != State.APPROVED) {
                        send("403 Forbidden", "text/plain; charset=utf-8", "Approval required", req.head);
                    } else {
                        send("200 OK", "text/plain; charset=utf-8", diagnostics(ip, words.korean), req.head);
                    }
                    break;
                case "/status":
                    State status = state(false);
                    // Connect treats the literal 'approved' as direct TCP authorization
                    // even without a multiplexer. A web grant must never signal it.
                    boolean full = status == State.APPROVED && mux != null && gate.full(ip);
                    String stateText = status == State.APPROVED && mux != null && !full
                            ? "web" : status.name().toLowerCase(Locale.ROOT);
                    byte[] body = latin(stateText);
                    try {
                        String headers = req.originGet && full ? muxHeaders : "";
                        OutputStream out = headers("200 OK", "text/plain; charset=utf-8", body.length, null, headers);
                        if (!req.head) out.write(body);
                    } catch (IOException ignored) { }
                    break;
                case "/":
                    send("200 OK", "text/html; charset=utf-8", words.html(ip, state(!req.head), mux != null && gate.full(ip)), req.head);
                    break;
                case "/guest":
                    // The full URL form shows this device only how its own request arrived.
                    send("200 OK", "text/html; charset=utf-8",
                            words.guestHtml(ip, state(!req.head), !req.head && !req.originGet), req.head);
                    break;
                default:
                    ConnectDownloads.File file = downloads.find(req.localPath);
                    if (file == null) send("404 Not Found", "text/plain; charset=utf-8",
                            "zRelay\n\n" + (words.korean ? "이 주소에는 페이지가 없어요.\n\n→ http://" : "There is no page at this address.\n\n→ http://")
                                    + localAuthority + "/\n", req.head);
                    else download(file, req.head);
            }
        }

        private void download(ConnectDownloads.File file, boolean head) {
            if (state(false) != State.APPROVED) {
                send("403 Forbidden", "text/plain; charset=utf-8",
                        "zRelay\n\n" + (words.korean ? "다운로드\n이 노트북은 지금 파일을 받을 수 없어요.\n\n→ http://"
                                : "Download\nThis laptop cannot get files now.\n\n→ http://")
                                + localAuthority + "/\n", head);
                return;
            }
            // Reserve workers for setup and status. Local transfers never spend the web budget.
            if (!downloadSlots.tryAcquire()) {
                send("503 Service Unavailable", "text/plain; charset=utf-8", words.korean
                        ? "zRelay\n\n공유하는 휴대폰\n다른 다운로드가 진행 중이에요.\n\n→ 잠시 후 다시 시도하세요.\n"
                        : "zRelay\n\nSharing phone\nOther downloads are running.\n\n→ Wait a moment, then retry.\n", head);
                return;
            }
            try (InputStream in = head ? null : file.open()) {
                OutputStream out = headers("200 OK", file.type, file.size, file.name);
                if (head) return;
                byte[] buffer = new byte[(int)Math.min(BULK_BUFFER, file.size)];
                for (long left = file.size; left > 0;) {
                    int n = in.read(buffer, 0, (int)Math.min(buffer.length, left));
                    if (n <= 0 || stopping || state(false) != State.APPROVED) return;
                    out.write(buffer, 0, n);
                    left -= n;
                    deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(HEADER_SECONDS);
                }
            } catch (IOException unavailable) {
                if (!committed) send("503 Service Unavailable", "text/plain; charset=utf-8", "zRelay", head);
            } finally {
                downloadSlots.release();
            }
        }

        private void send(String status, String type, String body, boolean head) {
            sendBytes(status, type, body.getBytes(StandardCharsets.UTF_8), head);
        }

        private OutputStream headers(String status, String type, long length, String attachment) throws IOException {
            return headers(status, type, length, attachment, "");
        }

        private OutputStream headers(String status, String type, long length, String attachment,
                String extra) throws IOException {
            committed = true;
            OutputStream out = client.getOutputStream();
            out.write(latin("HTTP/1.1 " + status + "\r\nConnection: close\r\nCache-Control: no-store\r\n"
                    + "X-DNS-Prefetch-Control: off\r\nX-Content-Type-Options: nosniff\r\nX-Frame-Options: DENY\r\n"
                    + "Referrer-Policy: no-referrer\r\nContent-Security-Policy: " + words.csp() + "\r\n"
                    // An open page reads this and follows a change of the language on the phone.
                    + (type.endsWith("utf-8") ? "Content-Language: " + (words.korean ? "ko" : "en") + "\r\n" : "")
                    + (attachment == null ? "" : "Cross-Origin-Resource-Policy: same-origin\r\n"
                            + "Content-Disposition: attachment; filename=\"" + attachment + "\"\r\n")
                    + extra + "Content-Type: " + type + "\r\nContent-Length: " + length + "\r\n\r\n"));
            return out;
        }

        private void sendBytes(String status, String type, byte[] content, boolean head) {
            if (committed || client.isClosed()) return;
            try {
                OutputStream out = headers(status, type, content.length, null);
                if (!head) out.write(content);
            } catch (IOException ignored) { }
        }

    }

    // Android's socket adaptor can hold the channel blocking lock for the
    // entire upload read. Direct channel writes keep the reply independent.
    // Only the ordinary CONNECT and UDP downlink worker owns this buffer.
    private static OutputStream duplexOutput(Socket socket) throws IOException {
        SocketChannel channel = socket.getChannel();
        if (channel == null) return socket.getOutputStream();
        return new OutputStream() {
            private ByteBuffer buffer;
            @Override public void write(int value) throws IOException {
                write(new byte[]{(byte)value}, 0, 1);
            }
            @Override public void write(byte[] bytes, int offset, int length) throws IOException {
                if (buffer == null || buffer.array() != bytes) buffer = ByteBuffer.wrap(bytes);
                buffer.clear();
                buffer.limit(offset + length);
                buffer.position(offset);
                while (buffer.hasRemaining()) {
                    if (channel.write(buffer) <= 0) throw new IOException("Blocking channel write stalled");
                }
            }
        };
    }

    private static byte[] latin(String text) { return text.getBytes(StandardCharsets.ISO_8859_1); }

    private static final class BadRequest extends Exception {
        private static final long serialVersionUID = 1L;
    }

    private static final class Request {
        boolean head, tunnel, udp, ping, originGet, checkApproval, mux, canWait;
        int port;
        String host, localPath, login;
        byte[] header;
        long length;
    }

    /** Reads chunks until CRLF CRLF, leaving early HTTP body or TLS bytes in the same buffer. */
    private static final class ClientStream extends BufferedInputStream {
        ClientStream(InputStream in) { super(in, SMALL_BUFFER); }
        int pending() { return count - pos; }
        int start() { return pos; }
        byte[] buffer() { return buf; }
        InputStream socketInput() { return in; }

        // The upload worker owns this buffer. send() completes before the next
        // read, so complete frames can be sent directly, including header tails.
        int readDatagram(DatagramPacket packet) throws IOException {
            if (pending() < 2) require(2);
            int size = ((buf[pos] & 255) << 8) | (buf[pos + 1] & 255);
            pos += 2;
            if (size > MAX_DATAGRAM) throw new IOException("Invalid datagram length");
            if (pending() < size) require(size);
            packet.setData(buf, pos, size);
            pos += size;
            return size;
        }

        // Preserve a split prefix or payload and keep any prefetched next frames.
        private void require(int size) throws IOException {
            byte[] data = size > buf.length ? new byte[MAX_DATAGRAM] : buf;
            int keep = pending();
            if (keep > 0) System.arraycopy(buf, pos, data, 0, keep);
            if (data != buf) buf = data;
            pos = 0;
            count = keep;
            while (count < size) {
                int n = in.read(data, count, data.length - count);
                if (n <= 0) throw new EOFException();
                count += n;
            }
        }

        // Only the session thread reads the header before handing off to the upload worker.
        String readHeader() throws IOException, BadRequest {
            mark(MAX_HEADER);
            int last = 0;
            while (pos < MAX_HEADER) {
                if (pos == count) {
                    if (super.read() == -1) throw new EOFException();
                    --pos;
                }
                byte[] bytes = buf;
                int end = Math.min(count, MAX_HEADER);
                for (int i = pos; i < end; ++i) {
                    int ch = bytes[i] & 255;
                    if (ch == 127 || (ch < 32 && ch != 13 && ch != 10 && ch != 9)) throw new BadRequest();
                    last = (last << 8) | ch;
                    if (last == 0x0d0a0d0a) {
                        pos = i + 1;
                        markpos = -1;
                        return new String(bytes, 0, pos, StandardCharsets.ISO_8859_1);
                    }
                }
                pos = end;
            }
            throw new BadRequest();
        }
    }

    private static Request parse(String head, String localAuthority, int wpadPort, boolean extended) throws BadRequest {
        String[] lines = LINES.split(head);
        if (lines.length == 0 || lines.length > 101) throw new BadRequest();
        for (String line : lines) if (line.indexOf('\r') >= 0 || line.indexOf('\n') >= 0) throw new BadRequest();
        String[] line = lines[0].split(" ", -1);
        if (line.length != 3 || !(line[2].equals("HTTP/1.1") || line[2].equals("HTTP/1.0"))
                || !TARGET.matcher(line[1]).matches()) throw new BadRequest();
        Request req = new Request();
        if (line[0].equals("ZMUX")) {
            if (wpadPort != 0 || !head.equals("ZMUX /mux HTTP/1.1\r\nHost: " + localAuthority + "\r\n\r\n"))
                throw new BadRequest();
            req.mux = true;
            return req;
        }
        req.udp = line[0].equals("ZUDP");
        req.ping = line[0].equals("ZPING");
        req.tunnel = req.udp || req.ping || line[0].equals("CONNECT");
        if (!req.tunnel && !METHODS.matcher(line[0]).matches()) throw new BadRequest();

        String hostField = null;
        boolean lengthSeen = false;
        String[] names = new String[lines.length];
        Set<String> remove = new HashSet<>();
        for (int i = 1; i < lines.length; ++i) {
            int colon = lines[i].indexOf(':');
            if (colon < 1) throw new BadRequest();
            String name = lines[i].substring(0, colon).toLowerCase(Locale.ROOT);
            if (!TOKEN.matcher(name).matches()) throw new BadRequest();
            names[i] = name;
            String value = lines[i].substring(colon + 1).trim();
            switch (name) {
                case "host":
                    if (hostField != null || value.isEmpty()) throw new BadRequest();
                    hostField = value;
                    break;
                case "x-zrelay-check":
                    if (req.checkApproval || !"approval".equals(value)) throw new BadRequest();
                    req.checkApproval = true;
                    break;
                case "x-zrelay-login":
                    if (req.login != null || value.isEmpty() || value.length() > 288) throw new BadRequest();
                    req.login = value;
                    break;
                case "content-length":
                    if (lengthSeen || !LENGTH.matcher(value).matches()) throw new BadRequest();
                    try { req.length = Long.parseLong(value); }
                    catch (NumberFormatException e) { throw new BadRequest(); }
                    lengthSeen = true;
                    break;
                case "transfer-encoding": case "expect": case "upgrade": case "trailer":
                    throw new BadRequest();
                case "connection": case "proxy-connection":
                    for (String part : value.split(",", -1)) {
                        String field = part.trim().toLowerCase(Locale.ROOT);
                        if (!TOKEN.matcher(field).matches() || field.equals("host") || field.equals("content-length"))
                            throw new BadRequest();
                        remove.add(field);
                    }
                    break;
                default: break;
            }
        }
        if ((req.udp || req.ping) && (!"HTTP/1.1".equals(line[2]) || !line[1].equalsIgnoreCase(hostField)))
            throw new BadRequest();
        if (hostField == null && "HTTP/1.1".equals(line[2])) throw new BadRequest();
        if (req.checkApproval && (wpadPort != 0 || !localAuthority.equals(hostField)
                || !"GET".equals(line[0]) || !DISCOVERY_PATH.matcher(line[1]).matches()
                || remove.contains("x-zrelay-check"))) throw new BadRequest();
        // A credential must never be forwarded, or accepted through the WPAD listener.
        if (req.login != null) {
            if (!extended || wpadPort != 0 || !localAuthority.equals(hostField)
                    || !("POST /mac-login HTTP/1.1".equals(lines[0]) && req.login.length()<=256
                        || "POST /mac-approve HTTP/1.1".equals(lines[0])
                        || "POST /connect-approve HTTP/1.1".equals(lines[0])
                        || "POST /pair-code HTTP/1.1".equals(lines[0])
                        || "POST /pair-finish HTTP/1.1".equals(lines[0]))
                    || !lengthSeen || req.length != 0 || remove.contains("x-zrelay-login")) throw new BadRequest();
            req.localPath = line[1];
            return req;
        }
        // The dedicated listener serves only the origin-form WPAD request.
        // Never expose the portal, accept a suffix domain or forward traffic here.
        if (wpadPort != 0) {
            if (!"/wpad.dat".equals(line[1]) || hostField == null) throw new BadRequest();
            String suffix = ":" + wpadPort;
            String host = hostField.endsWith(suffix)
                    ? hostField.substring(0, hostField.length() - suffix.length()) : hostField;
            if (!"wpad".equalsIgnoreCase(host) && !"wpad.".equalsIgnoreCase(host)
                    && !localAuthority.substring(0, localAuthority.indexOf(':')).equals(host))
                throw new BadRequest();
        }
        if (wpadPort != 0 || localAuthority.equals(hostField)) {
            req.head = "HEAD".equals(line[0]);
            if ((!req.head && !"GET".equals(line[0])) || req.length != 0) throw new BadRequest();
            String target = line[1], base = "http://" + localAuthority;
            req.originGet = !req.head && target.startsWith("/");
            if (target.startsWith(base + "/")) target = target.substring(base.length());
            if (!target.startsWith("/") || target.startsWith("//")) throw new BadRequest();
            req.localPath = target;
            return req;
        }

        URI uri;
        try { uri = new URI(req.tunnel ? "https://" + line[1] : line[1]); }
        catch (URISyntaxException e) { throw new BadRequest(); }
        if (uri.getHost() == null || uri.getRawUserInfo() != null || uri.getRawFragment() != null
                || uri.getRawAuthority().endsWith(":")) throw new BadRequest();
        String host = uri.getHost();
        int port = req.tunnel ? uri.getPort() : 80;
        if (req.ping) {
            if (port != 0) throw new BadRequest();
        } else if (port < 1 || port > 65535 || (req.tunnel && !req.udp && !extended && port != 443)) {
            throw new BadRequest();
        }
        req.port = port;
        req.canWait = req.length == 0 && (line[0].equals("GET") || line[0].equals("HEAD")
                || (line[0].equals("CONNECT") && port == 443));
        if (hostField != null && !host.equalsIgnoreCase(hostField)
                && !(host + ":" + port).equalsIgnoreCase(hostField)) throw new BadRequest();
        req.host = host.startsWith("[") ? host.substring(1, host.length()-1) : host;
        if (req.host.indexOf('%') >= 0) throw new BadRequest();
        if (req.tunnel) {
            if (req.length != 0 || !(host + ":" + port).equalsIgnoreCase(line[1]))
                throw new BadRequest();
            return req;
        }
        if (!"http".equalsIgnoreCase(uri.getScheme()) || (uri.getPort() != -1 && uri.getPort() != port))
            throw new BadRequest();
        String path = uri.getRawPath();
        if (path.isEmpty()) path = "/";
        if (uri.getRawQuery() != null) path += "?" + uri.getRawQuery();
        StringBuilder forward = new StringBuilder(line[0]).append(' ').append(path)
                .append(" HTTP/1.1\r\nHost: ").append(host).append("\r\nConnection: close\r\n");
        if (lengthSeen) forward.append("Content-Length: ").append(req.length).append("\r\n");
        for (int i = 1; i < lines.length; ++i) {
            String n = names[i];
            if (remove.contains(n) || n.equals("connection") || n.equals("host") || n.equals("te")
                    || n.equals("keep-alive") || n.equals("content-length") || n.startsWith("proxy-")
                    || n.equals("forwarded") || n.startsWith("x-forwarded-") || n.equals("x-real-ip")) continue;
            forward.append(lines[i]).append("\r\n");
        }
        req.header = latin(forward.append("\r\n").toString());
        return req;
    }
}
