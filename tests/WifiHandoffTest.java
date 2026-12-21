package ai.twolab.relay;

import static ai.twolab.relay.WifiHandoff.Action.*;
import static ai.twolab.relay.WifiHandoff.Link.*;

public final class WifiHandoffTest {
    public static void main(String[] args) {
        // VPNs can advertise their underlying transports. Only a physical station blocks startup.
        assert !WifiHandoff.station(false,false,false);
        assert !WifiHandoff.station(true,true,false);
        assert !WifiHandoff.station(true,false,true);
        assert WifiHandoff.station(true,false,false);

        WifiHandoff h=new WifiHandoff();
        assert h.check(FREE,1,true,0)==NONE : "normal resume must not start sharing";
        h.begin(1,true,0);
        assert h.check(FREE,1,true,0)==START : "no station";
        assert h.check(FREE,1,true,1)==NONE : "never start twice";

        h.begin(2,false,0);
        assert h.check(CONNECTED,2,true,1)==NONE : "permission not granted yet";
        h.permissionResult(false);
        assert !h.pending();
        h.begin(2,false,0);
        h.permissionResult(true);
        assert h.check(CONNECTED,2,true,50)==OPEN_SETTINGS;
        assert h.check(FREE,2,true,51)==NONE : "no launch while Settings is open";
        h.returned(100);
        h.returned(200);
        assert h.check(CONNECTED,2,true,210)==RETRY : "allow time for Android to publish the disconnect";
        assert h.check(FREE,2,true,400)==START : "no broadcast or second tap needed";
        assert h.check(FREE,2,true,401)==NONE;

        for(WifiHandoff.Link blocked:new WifiHandoff.Link[]{CONNECTED,OFF}){
            h.begin(3,true,0);
            assert h.check(blocked,3,true,0)==OPEN_SETTINGS;
            h.returned(100);
            assert h.check(blocked,3,true,4000)==STOP : "returned unchanged";
            assert h.check(FREE,3,true,4100)==NONE : "later network change after cancel";
            h.begin(3,true,0);
            assert h.check(blocked,3,true,0)==OPEN_SETTINGS;
            h.cancel();
            h.returned(300);
            assert h.check(FREE,3,true,300)==NONE;
        }
        h.begin(4,true,0);
        assert h.check(UNKNOWN,4,true,0)==STOP : "unavailable network service";
        h.begin(4,true,0);
        assert h.check(FREE,5,true,100)==STOP : "changed settings";
        h.begin(4,true,0);
        assert h.check(FREE,4,false,100)==STOP : "revoked consent, permission or another session";
        h.begin(4,true,0);
        assert h.check(CONNECTED,4,true,10)==OPEN_SETTINGS;
        h.returned(600000);
        assert h.check(FREE,4,true,600000)==STOP : "stale request";
        System.out.println("Wi-Fi handoff PASS: permissions, VPN, Settings return, delayed disconnect, cancel and stale requests");
    }
}
