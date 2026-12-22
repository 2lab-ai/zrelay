package ai.twolab.relay;

import static ai.twolab.relay.WifiHandoff.Action.*;
import static ai.twolab.relay.WifiHandoff.Link.*;

public final class WifiHandoffTest {
    private static RelaySettings power(boolean steady,boolean dim) {
        return new RelaySettings(8787,0,0,0,true,true,true,true,false,true,false,"","",
                LocalProxy.DEFAULT_SESSIONS,RelaySettings.DEFAULT_SPLICE,true,steady,dim);
    }

    private static void powerChoices() throws Exception {
        android.content.Context fresh=new android.content.Context();
        RelaySettings first=RelaySettings.load(fresh);
        assert first.steady && !first.dim : "fast connection on, dimmed screen off";
        // A profile saved without the two choices keeps everything it had and gains the defaults.
        android.content.Context saved=new android.content.Context();
        saved.getSharedPreferences("relay-preferences",0).edit().putInt("port",9000).putInt("budget",42)
                .putBoolean("https",true).putBoolean("korean",true).apply();
        RelaySettings loaded=RelaySettings.load(saved);
        assert loaded.port==9000 && loaded.budgetMB==42 && loaded.korean && loaded.steady && !loaded.dim;
        for(boolean steady:new boolean[]{true,false}) for(boolean dim:new boolean[]{true,false}) {
            android.content.Context app=new android.content.Context();
            power(steady,dim).save(app);
            RelaySettings read=RelaySettings.load(app);
            assert read.steady==steady && read.dim==dim;
            read.acceptNotice(app);
            long revision=RelaySettings.revision(app);
            RelaySettings.markReady(app,revision,3,5L);
            power(!steady,!dim).savePower(app);
            read=RelaySettings.load(app);
            assert read.steady==!steady && read.dim==!dim;
            assert read.noticeAccepted(app) : "a power choice changes no data flow";
            assert RelaySettings.revision(app)==revision && read.consumeSession(named(app),3,6L)
                    : "a power choice keeps the running session recoverable";
        }
    }

    private static android.content.Context named(android.content.Context app) {
        app.getSharedPreferences("relay-preferences",0).edit().putString("name","n").putString("sealed","s").apply();
        return app;
    }

    // The phone's language applies until a person chooses one.
    private static void language() {
        java.util.Locale before=java.util.Locale.getDefault();
        try {
            for(String[] pair:new String[][]{{"ko","KR"},{"en","US"},{"de","DE"}}) {
                java.util.Locale.setDefault(new java.util.Locale(pair[0],pair[1]));
                android.content.Context app=new android.content.Context();
                assert RelaySettings.isKorean(app)==pair[0].equals("ko");
                assert RelaySettings.load(app).korean==RelaySettings.isKorean(app);
                for(boolean chosen:new boolean[]{true,false}) {
                    app.getSharedPreferences("relay-preferences",0).edit().putBoolean("korean",chosen).apply();
                    assert RelaySettings.isKorean(app)==chosen && RelaySettings.load(app).korean==chosen;
                }
            }
        } finally { java.util.Locale.setDefault(before); }
    }

    public static void main(String[] args) throws Exception {
        powerChoices();
        language();
        System.out.println("Power settings PASS: defaults, saved profiles, every combination, consent, recovery and language");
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
        // The system screen opens only for the network. The permission dialog of a first start stays in front.
        h.begin(5,false,0);
        for(int i=0;i<5;i++)assert !h.leaving()&&h.free(FREE)==0 : "a permission dialog is not the Wi-Fi screen";
        h.permissionResult(true);
        assert !h.leaving()&&h.check(CONNECTED,5,true,10)==OPEN_SETTINGS&&h.leaving();
        assert h.free(CONNECTED)==0&&h.free(FREE)==1&&h.free(UNKNOWN)==0 : "a network that is only changing is not gone";
        assert h.free(FREE)==1&&h.free(FREE)==2 : "two reads in a row";
        assert !h.expired(299_999)&&h.expired(300_000);
        h.returned(1000);
        assert !h.leaving()&&h.free(FREE)==0&&h.check(FREE,5,true,1000)==START&&!h.expired(900_000);
        h.begin(6,true,0);
        assert h.check(OFF,6,true,0)==OPEN_SETTINGS&&h.free(FREE)==1 : "each start counts again";
        h.cancel();
        assert !h.leaving()&&h.free(FREE)==0 : "cancel stops following the network";
        System.out.println("Wi-Fi handoff PASS: permissions, VPN, Settings return, delayed disconnect, cancel and stale requests");
    }
}
