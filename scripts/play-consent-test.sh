#!/usr/bin/env bash
# Compile the real RelaySettings against in-memory storage. No Android device, key or network used.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
src=${1:-app/src/main/java/ai/twolab/relay}
mkdir -p "$work"/{src,out}
cd "$work/src"
cat > Build.java <<'JAVA'
package android.os;
public final class Build {
    public static final class VERSION {public static int SDK_INT=32;}
}
JAVA
cat > Context.java <<'JAVA'
package android.content;
public final class Context {
    public static final int MODE_PRIVATE=0;
    private final SharedPreferences prefs=new SharedPreferences();
    public SharedPreferences getSharedPreferences(String file,int mode) {
        if (!"relay-preferences".equals(file)||mode!=MODE_PRIVATE) throw new AssertionError();
        return prefs;
    }
}
JAVA
cat > SharedPreferences.java <<'JAVA'
package android.content;
import java.util.*;
public final class SharedPreferences {
    private final Map<String,Object> values=new HashMap<>();
    public boolean contains(String key){return values.containsKey(key);}
    public int getInt(String k,int d){return (Integer)values.getOrDefault(k,d);}
    public long getLong(String k,long d){return (Long)values.getOrDefault(k,d);}
    public String getString(String k,String d){return (String)values.getOrDefault(k,d);}
    public boolean getBoolean(String k,boolean d){return (Boolean)values.getOrDefault(k,d);}
    public Editor edit(){return new Editor();}
    public final class Editor {
        private final Map<String,Object> change=new HashMap<>();
        public Editor putInt(String k,int v){change.put(k,v);return this;}
        public Editor putLong(String k,long v){change.put(k,v);return this;}
        public Editor putString(String k,String v){change.put(k,v);return this;}
        public Editor putBoolean(String k,boolean v){change.put(k,v);return this;}
        public Editor remove(String k){change.put(k,null);return this;}
        public void apply(){change.forEach((k,v)->{if(v==null)values.remove(k);else values.put(k,v);});}
        public boolean commit(){apply();return true;}
    }
}
JAVA
cat > KeyGenParameterSpec.java <<'JAVA'
package android.security.keystore;
public final class KeyGenParameterSpec implements java.security.spec.AlgorithmParameterSpec {
    public static final class Builder {
        public Builder(String name,int purposes){throw new AssertionError("Unexpected key request");}
        public Builder setBlockModes(String mode){throw new AssertionError();}
        public Builder setEncryptionPaddings(String p){throw new AssertionError();}
        public KeyGenParameterSpec build(){throw new AssertionError();}
    }
}
JAVA
cat > KeyProperties.java <<'JAVA'
package android.security.keystore;
public final class KeyProperties {
    public static final String KEY_ALGORITHM_AES="",BLOCK_MODE_GCM="",ENCRYPTION_PADDING_NONE="";
    public static final int PURPOSE_ENCRYPT=1,PURPOSE_DECRYPT=2;
}
JAVA
cat > Base64.java <<'JAVA'
package android.util;
public final class Base64 {
    public static final int NO_WRAP=2;
    public static String encodeToString(byte[] b,int f){throw new AssertionError();}
    public static byte[] decode(String s,int f){throw new AssertionError();}
}
JAVA
cat > SettingsConsentTest.java <<'JAVA'
package ai.twolab.relay;
import android.content.Context;
public final class SettingsConsentTest {
    private static RelaySettings settings(int mask,boolean korean) {
        return new RelaySettings(8787,0,0,0,(mask&1)!=0,true,(mask&2)!=0,true,korean,true,false,"","",
                LocalProxy.DEFAULT_SESSIONS,RelaySettings.DEFAULT_SPLICE,(mask&4)!=0);
    }
    public static void main(String[] args) throws Exception {
        assert RelaySettings.load(new Context()).maxSessions==32768 : "new phone capacity";
        for(int limit:new int[]{16,64,127,128,129,192}) {
            Context app=new Context();
            app.getSharedPreferences("relay-preferences",0).edit()
                    .putInt("maxSessions",limit).putInt("budget",42).apply();
            RelaySettings loaded=RelaySettings.load(app);
            assert loaded.maxSessions==(limit==128?32768:limit) : "saved capacity "+limit;
            assert loaded.budgetMB==42;
            loaded.save(app);
            assert RelaySettings.load(app).maxSessions==loaded.maxSessions;
        }
        Context appWithChoice=new Context();
        for(int limit:new int[]{32768,128,30000,16}) {
            new RelaySettings(8787,0,0,0,true,true,false,true,false,true,false,"","",limit).save(appWithChoice);
            assert RelaySettings.load(appWithChoice).maxSessions==limit : "explicit capacity "+limit;
            assert RelaySettings.setAllApps(appWithChoice,true).maxSessions==limit;
        }
        System.out.println("Settings capacity PASS: default, migration, custom limits and explicit 128");
        int pairs=0;
        Context fresh=new Context();
        RelaySettings first=RelaySettings.load(fresh);
        assert first.discovery && first.extended && first.allApps() : "All apps on at first launch";
        assert first.http && first.https : "both web protocols on at first launch";
        assert !first.noticeAccepted(fresh);
        first.acceptNotice(fresh);
        assert RelaySettings.load(fresh).noticeAccepted(fresh);
        RelaySettings web=RelaySettings.setAllApps(fresh,false);
        assert !web.allApps() && !web.extended && !web.noticeAccepted(fresh);
        assert web.http && web.https : "switching modes preserves web choices";
        web.acceptNotice(fresh);
        assert RelaySettings.load(fresh).noticeAccepted(fresh) && !RelaySettings.load(fresh).allApps();
        fresh.getSharedPreferences("relay-preferences",0).edit()
                .putString("name","my-phone").putString("sealed","unchanged").apply();
        RelaySettings.DEFAULT.save(fresh);
        RelaySettings reset=RelaySettings.load(fresh);
        assert reset.discovery && reset.extended && !reset.noticeAccepted(fresh) : "reset requires all-app consent";
        assert reset.http && reset.https : "reset restores both web protocols";
        assert RelaySettings.storedName(fresh).equals("my-phone");
        assert fresh.getSharedPreferences("relay-preferences",0).getString("sealed","").equals("unchanged");
        Context upgraded=new Context();
        settings(0,false).acceptNotice(upgraded);
        assert RelaySettings.load(upgraded).allApps() && !RelaySettings.load(upgraded).noticeAccepted(upgraded)
                : "web-only consent cannot enable all-app sharing";
        for(String key:new String[]{"discovery","extended"}) for(boolean choice:new boolean[]{true,false}) {
            Context profile=new Context();
            profile.getSharedPreferences("relay-preferences",0).edit().putBoolean(key,choice).apply();
            RelaySettings saved=RelaySettings.load(profile);
            assert saved.discovery==(key.equals("discovery") && choice);
            assert saved.extended==(key.equals("extended") && choice) : "preserve a partial profile";
        }
        System.out.println("All apps PASS: new phone, opt-out, reset, saved profiles and consent scope");
        for (String key : new String[]{"http", "https"}) for (boolean choice : new boolean[]{true,false}) {
            Context partial=new Context();
            partial.getSharedPreferences("relay-preferences",0).edit().putBoolean(key,choice).apply();
            RelaySettings saved=RelaySettings.load(partial);
            assert saved.http==(key.equals("http") ? choice : !choice) : "HTTP changed in partial profile";
            assert saved.https==(!key.equals("https") || choice) : "HTTPS changed in partial profile";
            saved.save(partial);
            assert RelaySettings.load(partial).http==saved.http && RelaySettings.load(partial).https==saved.https;
        }
        for(int sdk : new int[]{32,33,36}) for(int protocol=1;protocol<=3;protocol++) {
            android.os.Build.VERSION.SDK_INT=sdk;
            Context phone=new Context();
            boolean http=(protocol&1)!=0, https=(protocol&2)!=0;
            phone.getSharedPreferences("relay-preferences",0).edit()
                    .putBoolean("http",http).putBoolean("https",https)
                    .putInt("sharingNotice",(http?702:700)+(sdk>=33?10:0)).apply();
            RelaySettings loaded=RelaySettings.load(phone);
            assert loaded.http==http && loaded.https==https : "preserve saved web protocol choices";
            assert !loaded.noticeAccepted(phone) : "consent to a narrower text is not enough";
            loaded.acceptNotice(phone);
            assert RelaySettings.load(phone).noticeAccepted(phone);
            RelaySettings.DEFAULT.save(phone);
            RelaySettings defaults=RelaySettings.load(phone);
            assert defaults.allApps() && defaults.http && defaults.https;
            assert http || !defaults.noticeAccepted(phone) : "enabling cleartext requires fresh consent";
        }
        // An answer to a notice with fewer facts does not count for this one.
        for(int sdk : new int[]{32,33}) for(int mask=0;mask<8;mask++) {
            android.os.Build.VERSION.SDK_INT=sdk;
            Context phone=new Context();
            RelaySettings same=settings(mask,mask%2==0);
            same.save(phone);
            phone.getSharedPreferences("relay-preferences",0).edit().putInt("sharingNotice",800+mask+(sdk>=33?10:0)).apply();
            assert !RelaySettings.load(phone).noticeAccepted(phone) : "a notice with more facts is shown again";
            same.acceptNotice(phone);
            assert RelaySettings.load(phone).noticeAccepted(phone) : "and only once";
        }
        System.out.println("Web defaults PASS: fresh, reset, partial settings, saved choices and new disclosure");
        for(int mode=0;mode<8;mode++) {
            Context app=new Context();
            RelaySettings initial=settings(mode,true);
            initial.save(app);
            initial.acceptNotice(app);
            long generation=RelaySettings.revision(app);
            RelaySettings.markReady(app,generation,3,5L);
            RelaySettings full=RelaySettings.setAllApps(app,true);
            assert full.allApps() && full.discovery && full.extended;
            assert full.http==initial.http && full.https==initial.https && full.korean && full.openPage;
            if(!initial.allApps()) {
                assert !full.noticeAccepted(app);
                assert !app.getSharedPreferences("relay-preferences",0).contains("sessionReady");
                assert RelaySettings.revision(app)==generation : "the running session keeps its recovery";
            }
            full.acceptNotice(app);
            assert RelaySettings.setAllApps(app,true).noticeAccepted(app);
            RelaySettings restored=RelaySettings.setAllApps(app,false);
            assert !restored.noticeAccepted(app) && !restored.allApps();
            assert restored.discovery==initial.discovery;
            assert restored.extended==(initial.extended&&!initial.discovery);
        }
        for(int old=0;old<8;old++) for(int next=0;next<8;next++) {
            android.os.Build.VERSION.SDK_INT=32;
            Context app=new Context();
            assert !RelaySettings.load(app).noticeAccepted(app);
            RelaySettings prior=settings(old,false);
            prior.save(app);
            assert RelaySettings.load(app).extended==prior.extended;
            prior.acceptNotice(app);
            assert RelaySettings.load(app).noticeAccepted(app);
            long generation=RelaySettings.revision(app);
            RelaySettings.markReady(app,generation,3,5L);
            assert app.getSharedPreferences("relay-preferences",0).contains("sessionReady");
            settings(next,true).save(app);
            // Only the web protocols belong to the network that is open now.
            assert RelaySettings.revision(app)==generation+(((old^next)&2)==0?0:1);
            assert RelaySettings.load(app).extended==((next&4)!=0);
            assert !app.getSharedPreferences("relay-preferences",0).contains("sessionReady");
            assert !app.getSharedPreferences("relay-preferences",0).contains("sessionBoot");
            assert RelaySettings.load(app).noticeAccepted(app)==(old==next);
            prior.save(app);
            assert RelaySettings.load(app).noticeAccepted(app)==(old==next):
                "stale acceptance survived "+old+" -> "+next+" -> "+old;
            prior.acceptNotice(app);
            assert RelaySettings.load(app).noticeAccepted(app);
            android.os.Build.VERSION.SDK_INT=33;
            assert !RelaySettings.load(app).noticeAccepted(app);
            prior.acceptNotice(app);
            android.os.Build.VERSION.SDK_INT=36;
            assert RelaySettings.load(app).noticeAccepted(app);
            pairs++;
        }
        System.out.println("Settings consent PASS: "+pairs+" combinations, optional mode reversals, locale changes, OS 32/33/36, saved session invalidation");
    }
}
JAVA
cd - >/dev/null
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -Xlint:-options -proc:none -d "$work/out" \
    "$work/src/"*.java tests/WifiHandoffTest.java "$src"/{WifiHandoff,RelaySettings,SharingNotice,SessionRecovery,WifiProfile,ConnectDownloads,LocalProxy,MuxProtocol,MuxServer,NetworkPolicy,Upstream,RelayPage}.java
java -ea -cp "$work/out" ai.twolab.relay.SettingsConsentTest
java -ea -cp "$work/out" ai.twolab.relay.WifiHandoffTest
