package ai.twolab.relay;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.util.Collections;

/** The Wi-Fi lock follows an approved laptop and never outlives the session. */
public final class SteadyLinkTest {
    private static final String LAPTOP="192.168.49.2", PHONE="192.168.49.3";
    private static final String KEY="00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff";
    private static final class Counter implements SteadyLink.Lock {
        int taken,released;
        public void acquire(){assert taken==released : "taken twice";taken++;}
        public void release(){released++;assert taken==released : "released without a lock";}
    }
    private static NetworkPolicy policy(int[] changes) throws Exception {
        NetworkPolicy p=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->0);
        p.onChange(()->changes[0]++);
        return p;
    }

    public static void main(String[] args) throws Exception {
        assert !SteadyLink.lowLatency(30)&&!SteadyLink.lowLatency(33)&&SteadyLink.lowLatency(34)&&SteadyLink.lowLatency(36);

        int[] changes={0};
        NetworkPolicy p=policy(changes);
        Counter lock=new Counter();
        SteadyLink link=new SteadyLink(lock);
        assert !link.update(true,p.snapshot(),0)&&!link.held() : "nobody connected";
        p.status(PHONE,true);
        p.approve(PHONE,null);
        assert !link.update(true,p.snapshot(),0)&&lock.taken==0 : "a web guest does not need the lock";
        p.status(LAPTOP,true);
        p.identify(LAPTOP,KEY,false,true);
        assert !link.update(true,p.snapshot(),0)&&lock.taken==0 : "a pending laptop does not take it";
        int before=changes[0];
        assert p.approve(LAPTOP,KEY)&&changes[0]==before+1 : "an approval announces itself";
        assert !link.update(false,p.snapshot(),0)&&lock.taken==0 : "the choice is off or All apps is off";
        assert link.update(true,p.snapshot(),1000)&&link.held()&&lock.taken==1;

        long time=1000+SteadyLink.QUIET;
        assert link.update(true,p.snapshot(),time)&&!link.held()&&lock.released==1 : "an idle laptop lets it go";
        p.bytes(LAPTOP,1,1);
        assert link.update(true,p.snapshot(),time+1)&&link.held()&&lock.taken==2 : "traffic takes it again";
        for(int i=0;i<5;i++){p.bytes(LAPTOP,1,0);link.update(true,p.snapshot(),time+=SteadyLink.QUIET/2);}
        assert link.held()&&lock.taken==2 : "steady traffic keeps one lock";
        link.update(false,p.snapshot(),time);
        assert !link.held()&&lock.released==2 : "turning the choice off acts at once";
        link.update(true,p.snapshot(),time);
        before=changes[0];
        assert p.set(LAPTOP,false)&&changes[0]==before+1;
        assert !link.update(true,p.snapshot(),time)&&!link.held()&&lock.released==3 : "blocking releases it";
        assert p.unblock(LAPTOP);

        // Wi-Fi loss clears the clients before the network opens again.
        Counter lost=new Counter();
        SteadyLink second=new SteadyLink(lost);
        p.identify(LAPTOP,KEY,false,true);
        assert p.approve(LAPTOP,KEY)&&second.update(true,p.snapshot(),0)&&second.held();
        second.update(true,Collections.emptyList(),1);
        assert !second.held()&&lost.released==1 : "a lost network releases it";
        assert second.update(true,p.snapshot(),2)&&second.held();
        second.end();
        second.end();
        assert !second.held()&&lost.taken==2&&lost.released==2 : "stop and failure release it once";
        assert !second.update(true,p.snapshot(),3)&&lost.taken==2 : "a finished session never takes it again";

        // Requests, expiry and removal all reach the listener that raises the notification.
        long[] now={0};
        int[] seen={0};
        NetworkPolicy timed=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->now[0],1);
        timed.onChange(()->seen[0]++);
        timed.status(PHONE,false);
        assert seen[0]==0 : "a status check registers nobody";
        timed.status(PHONE,true);
        assert seen[0]==1;
        timed.status(PHONE,true);
        assert seen[0]==1 : "one request, one event";
        assert timed.approve(PHONE,null)&&seen[0]==2;
        now[0]=60_000;
        assert timed.expire().size()==1&&seen[0]==3 : "an expired approval asks again";
        now[0]=240_000;
        timed.expire();
        assert timed.snapshot().isEmpty()&&seen[0]==4 : "an abandoned request leaves the screen";
        System.out.println("Steady link PASS: lock mode, laptop only, idle release, choice off, block, network loss, stop and policy events");
    }
}
