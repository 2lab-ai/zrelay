package ai.twolab.relay;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;

public final class Cancel {
    private static final int BATCH = 1024*1024;
    private static final InetAddress LOOP = InetAddress.getLoopbackAddress();
    private static final AtomicLong up = new AtomicLong(), down = new AtomicLong();
    private static final AtomicInteger closed = new AtomicInteger(), cancels = new AtomicInteger();
    private static final AtomicBoolean approved = new AtomicBoolean();
    private static final LocalProxy.Kernel host = KernelRelay.available();
    private static final byte[] payload = new byte[BATCH];

    private static void require(boolean ok) {
        if (!ok) throw new AssertionError();
    }

    private static LocalProxy.Pipe tracked(Socket from, Socket to) throws IOException {
        LocalProxy.Pipe p = host.open(from, to);
        return new LocalProxy.Pipe() {
            public int move() throws IOException { return p.move(); }
            public void cancel() { cancels.incrementAndGet(); p.cancel(); }
            public void close() throws IOException { p.close(); closed.incrementAndGet(); }
        };
    }

    private static void transfer(Socket from, Socket to) throws IOException {
        from.getOutputStream().write(payload);
        byte[] got = new byte[BATCH];
        new DataInputStream(to.getInputStream()).readFully(got);
        require(Arrays.equals(payload,got));
    }

    public static void main(String[] args) throws Exception {
        require(host != null && LOOP instanceof Inet4Address);
        new Random(1218).nextBytes(payload);
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            public boolean unmetered() {return true;}
            public boolean local(String ip){return "127.0.0.1".equals(ip);}
            public LocalProxy.State status(String ip,boolean reg){return approved.get()?LocalProxy.State.APPROVED:LocalProxy.State.BLOCKED;}
            public boolean allowed(String ip){return approved.get() && local(ip);}
            public void bytes(String ip,long u,long d){up.addAndGet(u);down.addAndGet(d);}
        };
        int rounds = 30;
        try (ServerSocket origin = new ServerSocket(0, 8, LOOP);
             LocalProxy proxy = new LocalProxy((Inet4Address)LOOP, 0, gate, (h,p) -> {
                if (!"bench.invalid".equals(h) || p != 443) throw new IOException();
                return new Socket(LOOP,origin.getLocalPort());
             },true,true,false,LocalProxy.DEFAULT_SESSIONS,Cancel::tracked)) {
            origin.setSoTimeout(5000);
            long first = 0, last = 0;
            for (int r=1; r<=rounds; r++) {
                approved.set(true);
                try(Socket client = new Socket(LOOP,proxy.port())) {
                    client.setSoTimeout(5000);
                    client.getOutputStream().write(("CONNECT bench.invalid:443 HTTP/1.1\r\nHost: bench.invalid:443\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
                    byte[] ok="HTTP/1.1 200 Connection Established\r\n\r\n".getBytes(StandardCharsets.US_ASCII);
                    byte[] response = new byte[ok.length];
                    new DataInputStream(client.getInputStream()).readFully(response);
                    require(Arrays.equals(ok,response));
                    try(Socket upstream = origin.accept()) {
                        upstream.setSoTimeout(5000);
                        transfer(client,upstream);
                        transfer(upstream,client);
                        Thread.sleep(15);
                        require(up.get() == (long) r*BATCH && down.get() == (long) r*BATCH);
                        approved.set(false);
                        proxy.disconnect("127.0.0.1");
                        require(client.getInputStream().read() == -1 && upstream.getInputStream().read() == -1);
                        for(int i=0; i<100 && closed.get() < 2*r;i++)Thread.sleep(5);
                        System.out.printf("Round %d, cancels %d, closed %d, transferred %d, fallback %d%n",r,cancels.get(),closed.get(),proxy.kernelBytes(),proxy.fallbacks()); require(closed.get()==2*r && cancels.get()>=2*r);
                    }
                }
                try(java.util.stream.Stream<Path> files=Files.list(Paths.get("/proc/self/fd"))) {
                    last = files.count();
                    if (r==3) first = last;
                }
            }
            require(last==first && proxy.kernelBytes()>0 && proxy.fallbacks()==0);
            System.out.printf("PASS %d full-duplex sessions, %d each way, %d cancellations, %d closed, %d kernel bytes, %d fallbacks, process fd count from round 3 to %d = %d to %d.%n",
               rounds,up.get(),cancels.get(),closed.get(),proxy.kernelBytes(),proxy.fallbacks(),rounds,first,last);
        }
    }
}
