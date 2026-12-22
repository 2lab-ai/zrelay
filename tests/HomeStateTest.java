package ai.twolab.relay;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/** The order of cards and requests, driven by the real access policy. */
public final class HomeStateTest {
    private static final String MAC="192.168.49.2", PHONE="192.168.49.3", THIRD="192.168.49.4";
    private static final String KEY="a5cb87ee3173a5cb87ee3173a5cb87ee3173a5cb87ee3173a5cb87ee3173a5cb";
    private static long now;

    private static NetworkPolicy policy() throws Exception {
        return new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->now);
    }

    private static void phases() {
        assert HomeState.phase(false,false,false,false)==HomeState.Phase.OFF;
        assert HomeState.phase(false,false,false,true)==HomeState.Phase.STARTING : "permission dialog or a restart";
        assert HomeState.phase(true,false,false,false)==HomeState.Phase.STARTING;
        assert HomeState.phase(false,false,true,true)==HomeState.Phase.WIFI_SETTINGS : "explain the step before the wait";
        assert HomeState.phase(true,true,true,true)==HomeState.Phase.SHARING : "a live session wins";
    }

    private static void requests() throws Exception {
        NetworkPolicy p=policy();
        assert HomeState.request(p.snapshot())==null && HomeState.waiting(p.snapshot())==0;
        p.status(PHONE,true);
        p.status(MAC,true);
        assert HomeState.request(p.snapshot()).ip.equals(PHONE) : "the oldest request comes first";
        assert HomeState.waiting(p.snapshot())==2;
        p.status(THIRD,true);
        assert HomeState.request(p.snapshot()).ip.equals(PHONE) : "a new request never replaces the shown one";
        NetworkPolicy.Client shown=HomeState.request(p.snapshot());
        assert p.identify(PHONE,KEY,false) : "the shown device turns out to be a Mac";
        assert !p.approve(shown.ip,shown.mac) : "an answer for the old card is refused";
        assert HomeState.request(p.snapshot()).ip.equals(MAC) : "changed content moves behind the others";
        assert p.approve(MAC,null)&&p.set(THIRD,false);
        assert HomeState.connected(p.snapshot())==1 : "blocked devices are not connected";
        assert HomeState.request(p.snapshot()).mac.equals(KEY)&&p.approve(PHONE,KEY);
        assert HomeState.request(p.snapshot())==null&&HomeState.connected(p.snapshot())==2;
        // A web grant does not cover a Mac key that arrives later on the same address.
        assert p.identify(MAC,KEY.replace('a','b'),false);
        assert HomeState.request(p.snapshot()).ip.equals(MAC)&&HomeState.connected(p.snapshot())==1;
    }

    private static void cards() {
        for(int mask=0;mask<16;mask++){
            boolean quota=(mask&1)!=0,checking=(mask&2)!=0,offline=(mask&4)!=0,discovery=(mask&8)!=0;
            List<Trouble> found=HomeState.troubles(quota,checking,offline,discovery);
            assert found.size()==Integer.bitCount(mask);
            assert !quota||found.get(0)==Trouble.QUOTA : "a used-up limit stops everything, so it leads";
            assert HomeState.top(false,found)==(mask==0?HomeState.Top.NOTHING:HomeState.Top.TROUBLE);
            assert HomeState.top(true,found)==(quota?HomeState.Top.TROUBLE:HomeState.Top.REQUEST)
                    : "a request is on top unless the limit refuses every approval";
            assert HomeState.mayAllow(found)==(!quota&&!checking);
        }
    }

    private static void wording() {
        for(Trouble t:Trouble.values())for(boolean ko:new boolean[]{true,false}){
            assert !t.hop.name(ko).isEmpty()&&!t.title(ko).isEmpty()&&!t.detail(ko).isEmpty() : t;
            assert t.fix==Trouble.Fix.NONE||!t.fix.label(ko).isEmpty() : t;
            for(String other:new String[]{"휴대전화","핸드폰","스마트폰"})assert !(t.title(ko)+t.detail(ko)).contains(other) : t;
        }
        // Only a restriction by an owner and a check that ends by itself leave nothing to tap.
        for(Trouble t:Trouble.values())
            assert (t.fix==Trouble.Fix.NONE)==(t==Trouble.CHECKING||t==Trouble.WIFI_RESTRICTED) : t;
    }

    private static void stages() throws Exception {
        NetworkPolicy p=policy();
        p.status(THIRD,true);
        p.approve(THIRD,null);
        Set<Long> before=new HashSet<>(Collections.singletonList(p.snapshot().get(0).requestId));
        assert HomeState.stage(p.snapshot(),before,1,1)==HomeState.Stage.WAITING : "an earlier device is not the new one";
        assert HomeState.stage(p.snapshot(),before,2,1)==HomeState.Stage.JOINED;
        assert HomeState.stage(p.snapshot(),before,-1,-1)==HomeState.Stage.WAITING : "Android reports no count";
        p.status(MAC,true);
        assert HomeState.stage(p.snapshot(),before,2,1)==HomeState.Stage.ASKING;
        p.set(MAC,false);
        assert HomeState.stage(p.snapshot(),before,1,1)==HomeState.Stage.WAITING : "blocking leaves the screen waiting";
        p.status(PHONE,true);
        p.approve(PHONE,null);
        assert HomeState.stage(p.snapshot(),before,2,1)==HomeState.Stage.CONNECTED;
    }

    private static void taps() {
        HomeState.TapGuard guard=new HomeState.TapGuard();
        assert !guard.ready("1/1",5000) : "nothing shown";
        guard.show("1/1",5000);
        assert !guard.ready("1/1",5000+HomeState.TapGuard.SETTLE-1) : "the card just appeared under the finger";
        guard.show("1/1",5600);
        assert guard.ready("1/1",5000+HomeState.TapGuard.SETTLE) : "a redraw does not restart the wait";
        guard.show("1/2",6000);
        assert !guard.ready("1/1",9000)&&!guard.ready("1/2",6100)&&guard.ready("1/2",6700);
    }

    private static void speed() {
        HomeState.Speed s=new HomeState.Speed();
        s.sample(1_000_000,500,0);
        assert s.down()==0&&s.up()==0 : "the first sample has no rate";
        for(int i=1;i<=20;i++)s.sample(1_000_000+i*800_000L,500+i*80_000L,i*800L);
        assert Math.abs(s.down()-1_000_000)<20_000&&Math.abs(s.up()-100_000)<2_000 : s.down()+" "+s.up();
        for(int i=21;i<=60;i++)s.sample(17_000_000,1_600_500,i*800L);
        assert s.down()==0&&s.up()==0 : "an idle device reads zero";
        s.sample(10,10,60_000);
        assert s.down()==0 : "a new session starts again";
    }

    public static void main(String[] args) throws Exception {
        phases();requests();cards();wording();stages();taps();speed();
        System.out.println("Home state PASS: phases, request order, 16 card combinations, "+Trouble.values().length
                +" troubles in two languages, device stages, tap guard and speed");
    }
}
