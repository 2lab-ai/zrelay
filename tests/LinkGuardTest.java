package ai.twolab.relay;

import ai.twolab.relay.LinkGuard.DefaultRoute;
import java.io.IOException;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;
import static ai.twolab.relay.LinkGuard.DefaultRoute.Event.*;
import static ai.twolab.relay.LinkGuard.State.*;
import static ai.twolab.relay.LinkGuard.Decision.*;

public final class LinkGuardTest {
    private static void cadence() {
        LinkGuard g = new LinkGuard();
        g.ready(0);
        int checks=0, callbacks=0;
        for(long now=0,last=0;now<3_600_000;){
            now+=g.monitorDelay(false,now-last,false,false);
            callbacks++;
            if(now-last>=g.checkInterval(false)){
                checks++;
                last=now;
                assert g.observe(HEALTHY)==KEEP;
            }
        }
        assert callbacks==900 && checks==900;
        assert g.monitorDelay(false,0,false,true)==1000;
        assert g.monitorDelay(false,3500,false,true)==500;
        assert g.monitorDelay(false,4100,true,false)==1000;
        assert g.monitorDelay(true,250,false,false)==750;
        assert g.monitorDelay(true,1250,false,false)==0;
        assert g.observe(QUERY_FAILED)==CHECK;
        assert g.monitorDelay(false,50,false,false)==950;
        assert g.monitorDelay(false,1200,false,false)==0;
        assert g.monitorDelay(false,1200,true,false)==1000;
        assert g.observe(HEALTHY)==KEEP;
        assert g.monitorDelay(false,0,false,false)==4000;
    }
    private static long now() { return System.nanoTime() / 1_000_000L; }

    private static void handover() throws Exception {
        AtomicReference<String> active = new AtomicReference<>("wifi");
        AtomicInteger reads = new AtomicInteger(), opens = new AtomicInteger();
        DefaultRoute<String> route = new DefaultRoute<>(LinkGuardTest::now, () -> {
            reads.incrementAndGet();
            return active.get();
        });
        assert route.available("wifi") == NONE;
        assert route.open(now()+5000, n->n).equals("wifi") && reads.get() == 1;
        String selected = route.open(now()+5000, n -> {
            if (opens.incrementAndGet() == 1) {
                assert n.equals("wifi");
                active.set("vpn");
                throw new IOException();
            }
            return n;
        });
        // Never use a cached callback handle when the system default changes.
        assert selected.equals("vpn") && opens.get() == 2;
        assert route.available("vpn") == CHANGED;
        assert route.lost("wifi") == NONE && route.blocked("wifi",true) == NONE;
        assert !route.blocked();
        assert route.lost("vpn") == LOST && route.available("cell") == AVAILABLE;
        active.set("cell");
        IOException failure = new IOException();
        for (boolean switchAgain : new boolean[]{false,true}) {
            opens.set(0);
            try {
                route.open(now()+5000, n -> {
                    int count = opens.incrementAndGet();
                    if (switchAgain) active.set("network"+count);
                    throw failure;
                });
                throw new AssertionError();
            } catch (IOException ex) {
                assert ex == failure && opens.get() == (switchAgain ? 2 : 1);
            }
        }

        // A callback can race the null result of a system lookup. The worker
        // must read the new default even if nobody else will signal it.
        AtomicReference<DefaultRoute<String>> callback = new AtomicReference<>();
        AtomicInteger step = new AtomicInteger();
        DefaultRoute<String> transition = new DefaultRoute<>(LinkGuardTest::now, () -> {
            switch (step.incrementAndGet()) {
                case 1: return "wifi";
                case 2: callback.get().available("cell"); return null;
                default: return "cell";
            }
        });
        callback.set(transition);
        transition.available("wifi");
        assert transition.open(now()+1000, n -> {
            if (n.equals("wifi")) throw failure;
            return n;
        }).equals("cell");
    }

    private static void wake() throws Exception {
        ExecutorService workers = Executors.newFixedThreadPool(4);
        try {
            CountDownLatch checking = new CountDownLatch(4);
            DefaultRoute<String> route = new DefaultRoute<>(LinkGuardTest::now, () -> {
                checking.countDown();
                return "wifi";
            });
            route.available("wifi");
            assert route.blocked("wifi",true) == BLOCKED && route.blocked();
            assert route.blocked("wifi",true) == NONE;
            java.util.List<Future<String>> pending = new java.util.ArrayList<>();
            for(int i=0;i<4;i++)
                pending.add(workers.submit(() -> route.open(now()+5000, n->n)));
            assert checking.await(1,TimeUnit.SECONDS);
            for(Future<String> f:pending)assert !f.isDone();
            assert route.blocked("wifi",false) == UNBLOCKED;
            for(Future<String> f:pending)assert f.get(1,TimeUnit.SECONDS).equals("wifi");

            CountDownLatch missing = new CountDownLatch(1);
            DefaultRoute<String> offline = new DefaultRoute<>(LinkGuardTest::now, () -> {
                missing.countDown();
                return null;
            });
            Future<String> stopped = workers.submit(() -> offline.open(now()+5000, n->n));
            assert missing.await(1,TimeUnit.SECONDS);
            offline.close();
            assert stopped.get(1,TimeUnit.SECONDS) == null;
            assert offline.available("wifi") == NONE;
            assert offline.open(now()+5000, n -> { throw new AssertionError(); }) == null;
        } finally { workers.shutdownNow(); }
    }

    private static void bounds() throws Exception {
        AtomicLong clock = new AtomicLong(0);
        AtomicInteger reads = new AtomicInteger();
        DefaultRoute<String> offline = new DefaultRoute<>(clock::get,() -> {
            reads.incrementAndGet();
            clock.addAndGet(1500);
            return null;
        });
        assert offline.open(10000,n -> n) == null && reads.get() == 1;
        DefaultRoute<String> late = new DefaultRoute<>(clock::get,() -> {
            clock.incrementAndGet();
            return "wifi";
        });
        assert late.open(clock.get()+1,n -> { throw new AssertionError(); }) == null;
        Thread.currentThread().interrupt();
        try { assert late.open(10000,n -> n) == null; }
        finally { assert Thread.interrupted(); }
    }

    public static void main(String[] args) throws Exception {
        cadence();
        handover();
        wake();
        bounds();
        LinkGuard g = new LinkGuard();
        for(int i=0;i<100;i++) {
            assert g.observe(QUERY_FAILED)==CHECK && g.checking();
            assert g.observe(ADDRESS_MISSING)==CHECK;
            assert g.observe(GROUP_MISSING)==CHECK;
            assert g.observe(HEALTHY)==KEEP && !g.checking();
        }
        assert g.observe(GROUP_MISSING)==CHECK;
        assert g.observe(GROUP_MISSING)==RESTORE;
        assert g.beginRetry(0,false)==-1 && g.attempts()==0;
        int old=g.generation();
        assert g.beginRetry(0,true)==1000 && !g.current(old) && !g.checking();
        g.ready(3000);
        assert g.observe(HEALTHY)==KEEP;
        for(int i=0;i<3;i++) assert g.observe(ADDRESS_MISSING)==CHECK;
        assert g.observe(ADDRESS_MISSING)==RESTORE;
        assert g.beginRetry(5000,true)==3000;
        g.ready(10000);
        assert g.observe(CHANNEL_LOST)==RESTORE;
        assert g.beginRetry(15000,true)==8000;
        assert g.beginRetry(90000,true)==-1; // long failed startup never resets the cap
        g.ready(92000);
        assert g.beginRetry(151999,true)==-1;
        assert g.beginRetry(152000,true)==1000;
        assert g.observe(LISTENER_CLOSED)==RESTORE;
        for(LinkGuard.State bad : new LinkGuard.State[]{WIFI_OFF, PERMISSION_LOST, OTHER_NETWORK})
            assert g.observe(bad)==STOP;
        int current=g.generation();
        assert g.current(current);
        g.stop();
        assert !g.current(current) && !g.current(g.generation());
        assert g.beginRetry(999999,true)==-1 && g.observe(HEALTHY)==STOP;
        System.out.println("LinkGuard PASS: transient misses, handover, blocked network, bounded retry, stale callback, stop");
    }
}
