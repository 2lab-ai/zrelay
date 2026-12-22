package ai.twolab.relay;
import android.content.Context;
import android.net.wifi.p2p.*;
import android.os.Handler;
import static ai.twolab.relay.LinkGuard.Decision.*;
import static ai.twolab.relay.LinkGuard.State.*;
import java.util.*;
public final class DirectLab implements DirectGroup.Listener {
    static final String N="DIRECT-aa-Test",P="fixture-only",I="p2p0";
    static final WifiP2pGroup OWN=new WifiP2pGroup(N,P,I,true);
    static final WifiP2pGroup OTHER=new WifiP2pGroup("DIRECT-bb-Else",P,I,true);
    final Context c=new Context();
    final WifiP2pManager m=c.manager;
    boolean inactive;
    int probes;
    final DirectGroup group = new DirectGroup(c, this, Runnable::run, iface -> {
        assert I.equals(iface) : "Unexpected interface probe";
        probes++;
        return inactive;
    });
    int ready,failed,lost;
    public void ready(String name,String iface){assert name.equals(N)&&iface.equals(I);ready++;}
    public void failed(DirectGroup.Fault fault){failed++;}
    public void channelLost(){lost++;}
    void open(){group.start(N,P,false);m.answer(null);assert m.created==1;m.create.onSuccess();m.answer(OWN);assert ready==1&&failed==0;}
    void clean(){Handler.advance(50000);assert Handler.idle();assert m.queries.isEmpty();assert m.channel==null||m.channel.closed;}
    void stop(){group.close();m.answer(OWN);group.close();assert m.removed==1;clean();}
    LinkGuard.State probe(WifiP2pGroup reply){
        List<LinkGuard.State> seen=new ArrayList<>();
        group.check(seen::add);m.answer(reply);Handler.advance(4000);
        assert seen.size()==1;return seen.get(0);
    }
    static void continuity(){
        DirectLab a=new DirectLab();a.open();
        assert OWN.getClientList().isEmpty()&&a.probe(OWN)==HEALTHY;
        assert a.probe(null)==GROUP_MISSING;
        for(WifiP2pGroup partial:new WifiP2pGroup[]{new WifiP2pGroup(N,P,null,true),new WifiP2pGroup(N,P,"",true),new WifiP2pGroup(null,P,I,true),new WifiP2pGroup("",P,I,true)})
            assert a.probe(partial)==QUERY_FAILED;
        assert a.probe(OWN)==HEALTHY;
        List<LinkGuard.State> events=new ArrayList<>();
        a.group.check(events::add);
        Handler.advance(2999);assert events.isEmpty();
        Handler.advance(1);assert events.equals(Arrays.asList(QUERY_FAILED));
        a.m.answer(OTHER);assert events.size()==1;
        a.m.exception=new RuntimeException();a.group.check(events::add);
        a.m.exception=new SecurityException();a.group.check(events::add);
        assert events.equals(Arrays.asList(QUERY_FAILED,QUERY_FAILED,PERMISSION_LOST));
        assert a.probe(OWN)==HEALTHY;
        a.stop();assert a.ready==1 && a.lost==0 && a.failed==0;
        System.out.println("PASS idle owner, transient null/partial, 3s timeout, stale replies, exception and stop");
    }
    /** Replay the locked-screen failure: the endpoint works while Android omits group details. */
    static void lockedScreen() {
        DirectLab phone = new DirectLab();
        phone.open();
        WifiP2pConfig profile = phone.m.launched;
        LinkGuard guard = new LinkGuard();
        guard.ready(0);
        int original = guard.generation();
        WifiP2pGroup partial = new WifiP2pGroup(N, P, null, true);
        WifiP2pGroup[] replies = {null, null, null, null, OWN, partial, partial, partial, partial, OWN};
        // Each probe advances the virtual clock four seconds, for 30 minutes in total.
        for (int i = 0; i < 450; i++) {
            LinkGuard.State report = phone.probe(replies[i % replies.length]);
            assert guard.observe(LinkGuard.combine(HEALTHY, report)) == KEEP : i;
            assert !guard.checking() && guard.current(original) && guard.attempts() == 0;
            assert phone.m.created == 1 && phone.m.removed == 0 && !phone.m.channel.closed;
        }
        assert phone.ready == 1 && phone.failed == 0 && phone.lost == 0;
        assert phone.m.launched == profile && N.equals(profile.name) && P.equals(profile.pass);

        // Two null snapshots with the endpoint really gone must still trigger recovery.
        assert guard.observe(LinkGuard.combine(ADDRESS_MISSING, phone.probe(null))) == CHECK;
        assert guard.observe(LinkGuard.combine(ADDRESS_MISSING, phone.probe(null))) == RESTORE;
        assert guard.beginRetry(1_808_000L, true) == 1000 && !guard.current(original);
        phone.group.detach();
        assert phone.m.removed == 0 && phone.m.channel.closed && Handler.idle();
        Handler.advance(1000);

        DirectLab restored = new DirectLab();
        restored.group.start(profile.name, profile.pass, true);
        restored.m.answer(null);
        assert restored.m.created == 1 && restored.m.removed == 0;
        assert N.equals(restored.m.launched.name) && P.equals(restored.m.launched.pass);
        restored.m.create.onSuccess();
        restored.m.answer(OWN);
        assert restored.ready == 1 && restored.failed == 0;
        guard.ready(1_809_000L);
        assert guard.observe(LinkGuard.combine(HEALTHY, restored.probe(OWN))) == KEEP;
        guard.stop();
        restored.stop();
        assert guard.observe(HEALTHY) == STOP && guard.beginRetry(1_900_000L, true) == -1;
        System.out.println("PASS 450 locked-screen checks, real endpoint loss, same profile recovery and stop");
    }

    static void explicitLoss() {
        for (boolean revoked : new boolean[] {true, false}) {
            DirectLab phone = new DirectLab();
            phone.open();
            LinkGuard guard = new LinkGuard();
            guard.ready(0);
            LinkGuard.State report;
            if (revoked) {
                phone.m.exception = new SecurityException();
                List<LinkGuard.State> events = new ArrayList<>();
                phone.group.check(events::add);
                assert events.equals(Collections.singletonList(PERMISSION_LOST));
                report = events.get(0);
            } else {
                report = phone.probe(OTHER);
                assert report == OTHER_NETWORK;
            }
            assert guard.observe(LinkGuard.combine(HEALTHY, report)) == STOP;
            guard.stop();
            phone.group.detach();
            phone.clean();
            assert phone.m.removed == 0;
        }
        System.out.println("PASS healthy endpoint cannot override changed ownership or permission loss");
    }

    static void channels(){
        for(boolean detach:new boolean[]{false,true}){
            DirectLab a=new DirectLab();a.open();
            List<LinkGuard.State> events=new ArrayList<>();a.group.check(events::add);
            if(detach)a.group.detach();
            a.m.channel.lost.onChannelDisconnected();
            a.m.channel.lost.onChannelDisconnected();
            a.m.answer(OWN);
            assert a.lost==(detach?0:1)&&a.failed==0&&a.ready==1&&events.isEmpty();
            a.group.close();assert a.m.removed==0;a.clean();
        }
        DirectLab a=new DirectLab();a.open();
        a.group.check(state->{throw new AssertionError("late callback after stop");});
        a.group.close();a.m.answer(OTHER);a.m.answer(OWN);
        a.m.channel.lost.onChannelDisconnected();
        assert a.lost==0&&a.m.removed==1;a.clean();
        System.out.println("PASS actual channel loss once, detach/stop ignore stale callbacks");
    }
    static void reattach(){
        DirectLab a=new DirectLab();a.group.start(N,P,true);a.m.answer(OWN);
        assert a.ready==1&&a.m.created==0&&a.probe(OWN)==HEALTHY;a.stop();
        WifiP2pGroup[] refuse={OTHER,new WifiP2pGroup(N,P,I,false),new WifiP2pGroup(N,"other",I,true),new WifiP2pGroup(N,null,I,true),new WifiP2pGroup(N,"",I,true),new WifiP2pGroup(N,P,null,true),new WifiP2pGroup(N,P,"",true)};
        for(WifiP2pGroup existing:refuse){
            DirectLab b=new DirectLab();b.group.start(N,P,true);b.m.answer(existing);
            assert b.ready==0&&b.failed==1&&b.m.created==0&&b.m.removed==0;b.clean();
        }
        DirectLab fresh=new DirectLab();fresh.group.start(N,P,false);fresh.m.answer(OWN);
        assert fresh.failed==1&&fresh.ready==0&&fresh.m.created==0&&fresh.m.removed==0;fresh.clean();
        System.out.println("PASS verified recovery only, redacted/wrong password, unrelated owner and incomplete groups rejected");
    }
    static void shutdown(){
        for(WifiP2pGroup wrong:new WifiP2pGroup[]{OTHER,new WifiP2pGroup(N,P,I,false),new WifiP2pGroup(N,"other",I,true),new WifiP2pGroup(N,P,"p2p1",true)}){
            DirectLab b=new DirectLab();b.open();assert b.probe(wrong)==OTHER_NETWORK;b.group.close();assert b.m.removed==0;b.clean();
            DirectLab a=new DirectLab();a.open();a.group.close();a.m.answer(wrong);assert a.m.removed==0;a.clean();
        }
        DirectLab creating=new DirectLab();creating.group.start(N,P,false);creating.m.answer(null);creating.group.close();creating.m.create.onSuccess();
        creating.m.answer(OWN);assert creating.m.removed==1&&creating.ready==0;creating.clean();
        DirectLab late=new DirectLab();late.group.start(N,P,false);late.m.answer(null);late.group.close();Handler.advance(5001);late.m.create.onSuccess();
        assert late.m.removed==0&&late.ready==0;late.clean();
        DirectLab a=new DirectLab();a.open();a.group.close();
        DirectLab b=new DirectLab();b.group.start(N,P,true);assert b.failed==1&&b.ready==0;
        a.m.answer(OWN);assert a.m.removed==1;a.clean();b.clean();
        System.out.println("PASS foreign group never removed, stop during creation, stale callbacks and overlapping sessions");
    }

    /** A stale framework descriptor may remain while the actual interface is down. */
    static DirectLab waiting() {
        DirectLab a = new DirectLab();
        a.inactive = true;
        a.group.start(N, P, true);
        a.m.answer(OWN);
        assert a.ready == 0 && a.failed == 0 && a.probes == 1;
        assert a.m.created == 0 && a.m.removed == 0;
        Handler.advance(999);
        assert a.m.queries.isEmpty() && a.m.created == 0 && a.m.removed == 0;
        Handler.advance(1);
        assert a.m.queries.size() == 1 && a.m.created == 0 && a.m.removed == 0;
        return a;
    }

    static void stale() {
        DirectLab a = waiting();
        a.m.answer(OWN);
        assert a.probes == 2 && a.m.created == 1 && a.m.removed == 0;
        assert a.ready == 0 && a.failed == 0;
        assert N.equals(a.m.launched.name) && P.equals(a.m.launched.pass);
        a.inactive = false;
        a.m.create.onSuccess();
        a.m.answer(OWN);
        assert a.ready == 1 && a.failed == 0 && a.m.removed == 0;
        assert a.probe(OWN) == HEALTHY;
        a.stop();

        DirectLab restored = waiting();
        restored.inactive = false;
        restored.m.answer(OWN);
        assert restored.probes == 2;
        assert restored.ready == 1 && restored.failed == 0;
        assert restored.m.created == 0 && restored.m.removed == 0;
        restored.stop();
        System.out.println("PASS down twice 1s apart requests one fresh group, link recovery reattaches instead");
    }

    static void ownershipChanged() {
        for (WifiP2pGroup next : new WifiP2pGroup[]{
                OTHER, new WifiP2pGroup(N, P, I, false), new WifiP2pGroup(N, "foreign", I, true),
                new WifiP2pGroup(N, null, I, true), new WifiP2pGroup(N, P, null, true),
                new WifiP2pGroup(N, P, "p2p1", true)}) {
            DirectLab a = waiting();
            a.m.answer(next);
            assert a.ready == 0 && a.failed == 1;
            assert a.m.created == 0 && a.m.removed == 0;
            a.clean();
        }
        WifiP2pGroup busy = new WifiP2pGroup(N, P, I, true, true);
        DirectLab clients = waiting();
        clients.m.answer(busy);
        assert clients.m.created == 0 && clients.m.removed == 0;
        clients.group.detach();
        clients.clean();
        System.out.println("PASS identity changes and newly active clients never trigger create or remove");
    }

    static void staleCancelled() {
        for (boolean detach : new boolean[]{true, false}) {
            DirectLab a = waiting();
            if (detach) a.group.detach(); else a.group.close();
            a.m.answer(OWN);
            assert a.m.created == 0 && a.m.removed == 0;
            assert a.lost == 0 && a.ready == 0 && a.failed == 0;
            a.clean();
        }
        DirectLab early = new DirectLab();
        early.inactive = true;
        early.group.start(N, P, true);
        early.m.answer(OWN);
        early.group.close();
        early.clean();
        assert early.m.created == 0 && early.m.removed == 0;
        assert early.ready == 0 && early.failed == 0;

        DirectLab loss = waiting();
        loss.m.channel.lost.onChannelDisconnected();
        loss.m.answer(OWN);
        assert loss.lost == 1 && loss.failed == 0 && loss.ready == 0;
        assert loss.m.created == 0 && loss.m.removed == 0;
        loss.clean();
        System.out.println("PASS stop during delay, stop/detach/channel loss during second query ignore old callbacks");
    }

    static void pendingStartup() {
        DirectLab delayed = new DirectLab();
        delayed.inactive = true;
        delayed.group.start(N, P, false);
        delayed.m.answer(null);
        delayed.m.create.onSuccess();
        delayed.m.answer(OWN);
        assert delayed.ready == 0 && delayed.failed == 0;
        Handler.advance(499);
        assert delayed.m.queries.isEmpty();
        Handler.advance(1);
        assert delayed.m.queries.size() == 1;
        delayed.inactive = false;
        delayed.m.answer(OWN);
        Handler.advance(45001);
        assert delayed.ready == 1 && delayed.failed == 0 && delayed.m.removed == 0;
        delayed.stop();

        DirectLab hung = new DirectLab();
        hung.group.start(N, P, true);
        Handler.advance(44999);
        assert hung.ready == 0 && hung.failed == 0;
        Handler.advance(1);
        assert hung.failed == 1 && hung.m.channel.closed;
        hung.m.answer(OWN);
        assert hung.ready == 0 && hung.m.removed == 0 && hung.m.created == 0;
        hung.clean();

        DirectLab interrupted = waiting();
        interrupted.c.wifi.enabled = false;
        interrupted.m.answer(OWN);
        assert interrupted.failed == 1 && interrupted.ready == 0;
        assert interrupted.m.created == 0 && interrupted.m.removed == 0;
        interrupted.clean();
        System.out.println("PASS delayed interface, 45s startup deadline, Wi-Fi disabled before second reply");
    }

    public static void main(String[] args) {
        continuity();
        lockedScreen();
        explicitLoss();
        channels();
        reattach();
        shutdown();
        stale();
        ownershipChanged();
        staleCancelled();
        pendingStartup();
    }
}
