package ai.twolab.relay;

import static ai.twolab.relay.LinkGuard.State.*;
import static ai.twolab.relay.LinkGuard.Decision.*;

public final class LinkGuardTest {
    public static void main(String[] args) {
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
        System.out.println("LinkGuard PASS: transient misses, confirmed loss, bounded retry, stale callback, stop");
    }
}
