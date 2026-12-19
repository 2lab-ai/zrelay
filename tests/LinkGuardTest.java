package ai.twolab.relay;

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
    public static void main(String[] args) {
        cadence();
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
