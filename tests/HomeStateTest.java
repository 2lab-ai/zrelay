package ai.twolab.relay;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.util.Collections;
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
        assert HomeState.connectedDevices(p.snapshot()).size()==1 : "blocked devices are not connected";
        assert HomeState.request(p.snapshot()).mac.equals(KEY)&&p.approve(PHONE,KEY);
        assert HomeState.request(p.snapshot())==null&&HomeState.connectedDevices(p.snapshot()).size()==2;
        // A web grant does not cover a Mac key that arrives later on the same address.
        assert p.identify(MAC,KEY.replace('a','b'),false);
        assert HomeState.request(p.snapshot()).ip.equals(MAC)&&HomeState.connectedDevices(p.snapshot()).size()==1;
    }

    /** "+1 waiting" walks through the line. A choice lasts as long as that request waits. */
    private static void line() throws Exception {
        NetworkPolicy p=policy();
        assert HomeState.after(p.snapshot(),0)==null : "nobody waits";
        p.status(PHONE,true);
        long first=HomeState.request(p.snapshot(),0).requestId;
        assert HomeState.after(p.snapshot(),first).requestId==first : "one request stays where it is";
        p.status(MAC,true);
        p.status(THIRD,true);
        assert HomeState.request(p.snapshot(),0).ip.equals(PHONE) : "the oldest leads until a person chooses";
        NetworkPolicy.Client second=HomeState.after(p.snapshot(),first), third=HomeState.after(p.snapshot(),second.requestId);
        assert second.ip.equals(MAC)&&third.ip.equals(THIRD) : "the button shows the next request";
        assert HomeState.after(p.snapshot(),third.requestId).requestId==first : "after the last comes the first";
        assert HomeState.request(p.snapshot(),second.requestId).ip.equals(MAC) : "the chosen request stays on the card";
        p.set(PHONE,false);
        assert HomeState.request(p.snapshot(),second.requestId).ip.equals(MAC) : "an answer for another one changes nothing";
        assert p.identify(MAC,KEY,false);
        assert HomeState.request(p.snapshot(),second.requestId).ip.equals(THIRD) : "a changed request loses its place";
        assert HomeState.after(p.snapshot(),second.requestId).ip.equals(THIRD) : "a stale choice still leads to a live request";
    }

    private static void problems() {
        for(int mask=0;mask<16;mask++){
            boolean quota=(mask&1)!=0,checking=(mask&2)!=0,offline=(mask&4)!=0,discovery=(mask&8)!=0;
            List<Trouble> found=HomeState.troubles(quota,checking,offline,discovery);
            assert found.size()==Integer.bitCount(mask);
            assert !quota||found.get(0)==Trouble.QUOTA : "a used-up limit stops everything, so the title names it";
            assert HomeState.mayAllow(found)==(!quota&&!checking);
        }
    }

    private static void wording() {
        for(Trouble t:Trouble.values())for(boolean ko:new boolean[]{true,false}){
            assert !t.title(ko).isEmpty()&&t.detail(true).isEmpty()==t.detail(false).isEmpty() : t;
            assert t.fix==Trouble.Fix.NONE||!t.fix.label(ko).isEmpty() : t;
            for(String other:new String[]{"휴대전화","핸드폰","스마트폰"})assert !(t.title(ko)+t.detail(ko)).contains(other) : t;
        }
        // Only a check that ends by itself leaves nothing to tap.
        for(Trouble t:Trouble.values())assert (t.fix==Trouble.Fix.NONE)==(t==Trouble.CHECKING) : t;
    }

    /** Every state of the home screen: one title, at most one sentence and one action, and nothing to read while all is well. */
    private static void home() {
        HomeState.Phase[] phases=HomeState.Phase.values();
        for(boolean ko:new boolean[]{true,false}){
            for(HomeState.Phase phase:phases){
                HomeState.Home fine=HomeState.home(phase,null,false,false,ko);
                assert !fine.title.isEmpty()&&fine.sentence.isEmpty() : phase+" is fine and needs no sentence";
                assert (fine.fix==Trouble.Fix.START)==(phase==HomeState.Phase.OFF||phase==HomeState.Phase.WIFI_SETTINGS) : phase;
                for(Trouble t:Trouble.values()){
                    HomeState.Home h=HomeState.home(phase,t,false,true,ko);
                    if(phase==HomeState.Phase.STARTING){assert h.title.equals(fine.title)&&h.sentence.isEmpty()&&h.fix==Trouble.Fix.NONE;continue;}
                    assert h.title.equals(t.title(ko)) : "the problem takes the place of the usual title";
                    assert h.fix==t.fix;
                    assert !h.title.matches(".*[.。]")&&h.sentence.matches("|[^.]+(\\.[^. ][^.]*)*\\.") : "one sentence at most: "+h.sentence;
                    assert !h.sentence.contains(h.title)&&(h.fix.label(ko).isEmpty()||!h.sentence.contains(h.fix.label(ko))) : "each fact once: "+t;
                }
            }
            assert HomeState.home(HomeState.Phase.OFF,null,false,true,ko).title.equals(ko?"공유 꺼짐":"Sharing is off");
            assert HomeState.home(HomeState.Phase.SHARING,null,false,false,ko).title.equals(ko?"공유 중":"Sharing");
            assert !HomeState.home(HomeState.Phase.SHARING,null,true,false,ko).sentence.isEmpty() : "devices need a new approval after the Wi-Fi came back";
            assert !HomeState.home(HomeState.Phase.STARTING,null,true,false,ko).title.equals(HomeState.home(HomeState.Phase.STARTING,null,false,false,ko).title);
            // Battery limits are named while sharing, and one tap removes them. Sharing itself goes on.
            HomeState.Home limited=HomeState.home(HomeState.Phase.SHARING,null,false,true,ko);
            assert limited.fix==Trouble.Fix.EXEMPT && !limited.sentence.isEmpty() && limited.title.equals(ko?"공유 중":"Sharing");
            assert HomeState.home(HomeState.Phase.OFF,null,false,true,ko).fix==Trouble.Fix.START;
            HomeState.Internet none=HomeState.internet(SessionMeter.Recent.NONE,true,ko), slow=HomeState.internet(620,true,ko),
                    good=HomeState.internet(48,true,ko), idle=HomeState.internet(0,true,ko), dead=HomeState.internet(0,false,ko);
            assert none.problem && none.word.equals(ko?"응답 없음":"No reply") && none.value.isEmpty();
            assert slow.problem && slow.word.equals(ko?"느림":"Slow") && slow.value.equals("620 ms") && HomeState.internet(3140,true,ko).value.equals("3.1 s");
            assert !good.problem && good.word.equals(ko?"정상":"Good") && good.value.equals("48 ms");
            assert !idle.problem && idle.word.equals(ko?"연결됨":"Connected") && idle.value.isEmpty() && !dead.problem && !dead.word.equals(idle.word) && !dead.word.equals(good.word);
        }
    }

    /** A device shows a word only when it is not the usual case. */
    private static void devices() throws Exception {
        NetworkPolicy p=policy();
        p.status(PHONE,true);
        p.status(MAC,true);
        p.identify(MAC,KEY,false);
        for(boolean ko:new boolean[]{true,false}){
            assert HomeState.asks(HomeState.request(p.snapshot(),0),ko).contains(ko?"웹":"web");
            assert HomeState.asks(HomeState.after(p.snapshot(),HomeState.request(p.snapshot()).requestId),ko).contains("Mac");
        }
        p.approve(PHONE,null);
        p.approve(MAC,KEY);
        p.status(THIRD,true);
        p.set(THIRD,false);
        for(NetworkPolicy.Client c:p.snapshot())for(boolean ko:new boolean[]{true,false}){
            String word=HomeState.exception(c,ko);
            assert c.ip.equals(MAC)?word.isEmpty():word.equals(c.ip.equals(PHONE)?ko?"웹 전용":"Web only":ko?"차단됨":"Blocked") : c.ip+" "+word;
            assert HomeState.name(c,ko).equals(c.ip.equals(MAC)?"Mac A5CB":ko?"다른 기기":"Other device");
        }
    }

    private static boolean added(NetworkPolicy p,Set<String> before,boolean phone) {
        return HomeState.request(p.snapshot())==null&&HomeState.added(p.snapshot(),before,phone,true)!=null;
    }

    /** The code closes once the device being added is connected, and only then. */
    private static void adding() throws Exception {
        NetworkPolicy p=policy();
        p.status(THIRD,true);
        p.approve(THIRD,null);
        p.status(PHONE,true);
        Set<String> before=HomeState.connectedDevices(p.snapshot());
        assert before.size()==1 : "a device that only waits is not connected yet";
        assert !added(p,before,true) : "it still asks";
        p.approve(PHONE,null);
        assert added(p,before,true) : "it asked before the screen opened and is allowed now";
        assert HomeState.added(p.snapshot(),before,true,true).ip.equals(PHONE);
        assert !added(p,before,false) : "a browser is not the laptop with All apps";

        // The screen opens with two phones connected.
        before=HomeState.connectedDevices(p.snapshot());
        assert !added(p,before,true) : "an earlier device is not the new one";
        // A remembered Mac connects without a tap while the other phone still scans.
        p.status(MAC,true);
        assert p.identify(MAC,KEY,true)&&HomeState.request(p.snapshot())==null : "no question for a remembered Mac";
        assert !added(p,before,true) : "the Mac is not the other phone";
        assert added(p,before,false) : "for the laptop screen it is";
        assert HomeState.added(p.snapshot(),before,false,true).mac.equals(KEY);

        // The same devices ask again. They were connected when the screen opened.
        before=HomeState.connectedDevices(p.snapshot());
        assert p.set(PHONE,false)&&p.unblock(PHONE)&&p.approve(PHONE,null);
        assert !added(p,before,true) : "a renewed approval is not a new phone";
        // A laptop that browsed first and then opens Connect is the one being added.
        String key=KEY.replace('a','b');
        assert p.identify(THIRD,key,false)&&!added(p,before,false);
        assert p.approve(THIRD,key)&&added(p,before,false)&&!added(p,before,true);

        // Blocking leaves the code on the screen. Without discovery a laptop gets every port by hand.
        NetworkPolicy q=policy();
        Set<String> none=HomeState.connectedDevices(q.snapshot());
        q.status(MAC,true);
        assert q.set(MAC,false)&&!added(q,none,false) : "a blocked laptop is not connected";
        q.status(THIRD,true);
        assert q.approveManual(q.snapshot().get(1))&&added(q,none,false);
        assert !added(q,none,true) : "full access is never the other phone";
        // With All apps off every approval is for the web, so a laptop is a browser like any other.
        q.status(PHONE,true);
        assert q.approve(PHONE,null)&&q.set(THIRD,false);
        assert !added(q,none,false)&&HomeState.added(q.snapshot(),none,false,false)!=null;
    }

    private static void taps() throws Exception {
        NetworkPolicy p=policy();
        p.status(PHONE,true);
        p.status(MAC,true);
        NetworkPolicy.Client one=HomeState.request(p.snapshot()), two=HomeState.after(p.snapshot(),one.requestId);
        String full=HomeState.buttons(1,one,true), blockOnly=HomeState.buttons(1,one,false), next=HomeState.buttons(1,two,true);
        long settle=HomeState.TapGuard.SETTLE;
        HomeState.TapGuard guard=new HomeState.TapGuard();
        assert !guard.ready(full,5000) : "nothing shown";
        guard.show(full,5000);
        assert !guard.ready(full,5000+settle-1) : "the card just appeared under the finger";
        guard.show(full,5600);
        assert guard.ready(full,5000+settle) : "a redraw does not restart the wait";
        guard.show(next,6000);
        assert !guard.ready(full,9000)&&!guard.ready(next,6100)&&guard.ready(next,6700) : "each request waits for itself";

        // Only Block is shown while zRelay checks the Wi-Fi. Allow returns in the middle of a tap.
        guard.show(blockOnly,10_000);
        assert guard.ready(blockOnly,10_000+settle);
        guard.show(full,20_000);
        assert !guard.ready(full,20_100) : "Allow appeared a moment ago";
        assert !guard.ready(blockOnly,20_100) : "a button of the old layout no longer answers";
        assert guard.ready(full,20_000+settle);
        // And the other way around.
        guard.show(blockOnly,30_000);
        assert !guard.ready(blockOnly,30_100)&&!guard.ready(full,30_100+settle) : "Allow is gone";
        assert guard.ready(blockOnly,30_000+settle);
        // The card was drawn while the window was still covered.
        guard.restart(40_000);
        assert !guard.ready(blockOnly,40_000+settle-1)&&guard.ready(blockOnly,40_000+settle) : "the wait runs from the first moment a person sees it";
        // The same address asks in another session.
        assert !HomeState.buttons(2,one,true).equals(full);
    }

    /** The dark screen comes after the usual time whatever waits, and each reason lights it once. */
    private static void dimmer() throws Exception {
        NetworkPolicy p=policy();
        long after=HomeState.Dimmer.AFTER;
        List<Trouble> none=Collections.emptyList(), offline=Collections.singletonList(Trouble.NO_INTERNET);
        HomeState.Dimmer d=new HomeState.Dimmer();
        assert !d.news(1,p.snapshot(),none,1000)&&!d.due(1000+after-1)&&d.due(1000+after);
        d.touch(50_000);
        assert !d.due(50_000)&&d.due(50_000+after);

        p.status(PHONE,true);
        assert d.news(1,p.snapshot(),none,100_000) : "a new request lights the screen";
        for(long t=101_000;t<100_000+after;t+=1000)assert !d.news(1,p.snapshot(),none,t)&&!d.due(t) : "once";
        assert d.due(100_000+after) : "an unanswered request does not hold the screen";
        assert !d.news(1,p.snapshot(),none,150_000)&&d.due(150_000) : "it stays dark while nothing changes";
        p.status(MAC,true);
        assert d.news(1,p.snapshot(),none,151_000)&&!d.due(151_000) : "another request is news";
        assert d.news(1,p.snapshot(),offline,152_000)&&!d.news(1,p.snapshot(),offline,153_000) : "a problem is news once";
        assert d.due(152_000+after) : "a standing problem does not hold the screen";
        // Weak mobile data comes and goes. It must not keep lighting the screen.
        for(long t=180_000;t<240_000;t+=10_000){
            assert !d.news(1,p.snapshot(),none,t)&&!d.news(1,p.snapshot(),offline,t+5000) : "a flicker is no news";
        }
        // Last seen at 235 s. The screens look at least once a second, so the waiting requests stay known.
        for(long t=236_000;t<235_000+HomeState.Dimmer.AGAIN;t+=1000)assert !d.news(1,p.snapshot(),none,t);
        long again=235_000+HomeState.Dimmer.AGAIN;
        assert d.news(1,p.snapshot(),offline,again)&&!d.due(again) : "after a while it is a new problem";
        // A check of the Wi-Fi ends by itself and asks nothing of a person.
        List<Trouble> checking=Collections.singletonList(Trouble.CHECKING);
        assert !new HomeState.Dimmer().news(1,Collections.<NetworkPolicy.Client>emptyList(),checking,1);
        // The two screens share one memory, so the second one does not light up again.
        assert !d.news(1,p.snapshot(),offline,again+100);
    }

    /** A tap that ends the dark screen, and a second one right behind it, reach no button of the home screen. */
    private static void wake() throws Exception {
        NetworkPolicy p=policy();
        List<Trouble> none=Collections.emptyList();
        long after=HomeState.Dimmer.AFTER, settle=HomeState.TapGuard.SETTLE;
        HomeState.Dimmer d=new HomeState.Dimmer();
        d.back(0);
        assert !d.settling(0) : "nothing was dark";
        assert !d.news(1,p.snapshot(),none,60_000)&&!d.due(60_000)&&d.due(60_000+after) : "sharing that opens slowly is not dark at once";
        d.darken();
        assert d.settling(89_990) : "until the home screen has the focus, however long that takes";
        d.back(90_000);
        assert d.settling(90_000)&&d.settling(90_000+settle-1)&&!d.settling(90_000+settle);
        assert !d.due(90_000+after-1)&&d.due(90_000+after) : "then the usual time runs again";
        d.back(95_000);
        assert !d.settling(95_000) : "back from another screen";
        d.asked(true,96_000);
        assert !d.settling(96_000) : "a request answers through its own guard";
        d.asked(false,97_000);
        assert d.settling(97_000)&&d.settling(97_000+settle-1)&&!d.settling(97_000+settle) : "the screen moved under the finger";
        d.asked(false,99_000);
        assert !d.settling(99_000) : "nothing moved";
        // Request numbers start again in every session.
        p.status(PHONE,true);
        assert d.news(1,p.snapshot(),none,100_000)&&!d.news(1,p.snapshot(),none,101_000);
        assert d.news(2,p.snapshot(),none,102_000) : "the first request of the next session is news";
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
        phases();requests();line();problems();wording();home();devices();adding();taps();dimmer();wake();speed();
        System.out.println("Home state PASS: phases, request order, 16 problem combinations, "+Trouble.values().length
                +" problems and every home state in two languages, device words, both device flows, tap guard, dimmed screen and speed");
    }
}
