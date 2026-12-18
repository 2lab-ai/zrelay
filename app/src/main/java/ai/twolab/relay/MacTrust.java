package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.spec.X509EncodedKeySpec;
import java.util.*;

/** One signed discovery session. The only persistent value is SHA-256 of a user-approved SPKI. */
final class MacTrust implements LocalProxy.MacResponder {
    interface Store {
        Set<String> keys();
        void update(String key,boolean remember);
    }
    private static final class Challenge {
        final String nonce;
        final long issued;
        Challenge(String nonce,long issued){this.nonce=nonce;this.issued=issued;}
    }
    private final String session;
    private final NetworkPolicy policy;
    private final SessionMeter meter;
    private final Store store;
    private final NetworkPolicy.Clock clock;
    private final SecureRandom random=new SecureRandom();
    private final Map<String,Challenge> challenges=new HashMap<>();
    private long second=-1;
    private int issued;
    MacTrust(String session,NetworkPolicy policy,SessionMeter meter,Store store,NetworkPolicy.Clock clock){
        this.session=session;this.policy=policy;this.meter=meter;this.store=store;this.clock=clock;
    }
    static String code(String key){
        return (key.substring(0,4)+"-"+key.substring(4,8)+"-"+key.substring(8,12)).toUpperCase(Locale.ROOT);
    }
    private boolean available(String ip){
        LocalProxy.State state=policy.status(ip,false);
        return !meter.exhausted()&&(state==LocalProxy.State.APPROVED||state==LocalProxy.State.PENDING);
    }
    private synchronized String challenge(String ip){
        long now=clock.now();
        if(now/1000!=second){second=now/1000;issued=0;}
        if(++issued>24)return null;
        challenges.values().removeIf(c->now-c.issued>=30_000);
        if(challenges.size()>=64&&!challenges.containsKey(ip))return null;
        byte[] b=new byte[16];random.nextBytes(b);
        String nonce=DiscoveryProof.hex(b,b.length);
        challenges.put(ip,new Challenge(nonce,now));
        return nonce;
    }
    @Override public String respond(String ip,String credential){
        if(!available(ip))return null;
        if(credential==null)return challenge(ip);
        Challenge c;
        synchronized(this){c=challenges.remove(ip);}
        if(c==null||clock.now()-c.issued>=30_000||credential.length()>256)return null;
        String[] parts=credential.split("\\.",-1);
        if(parts.length!=3||!parts[0].equals(c.nonce))return null;
        try{
            byte[] spki=Base64.getDecoder().decode(parts[1]);
            // DER id-ecPublicKey, namedCurve prime256v1, uncompressed 65-byte point.
            if(spki.length!=91||!DiscoveryProof.hex(spki,27).equals(
                    "3059301306072a8648ce3d020106082a8648ce3d03010703420004"))return null;
            PublicKey key=KeyFactory.getInstance("EC").generatePublic(new X509EncodedKeySpec(spki));
            Signature verifier=Signature.getInstance("SHA256withECDSA");
            verifier.initVerify(key);
            verifier.update(("zRelay-Mac-1 "+c.nonce+" "+session+" "+ip).getBytes(StandardCharsets.UTF_8));
            if(!verifier.verify(Base64.getDecoder().decode(parts[2])))return null;
            String digest=DiscoveryProof.hex(MessageDigest.getInstance("SHA-256").digest(spki),32);
            // Key lookup, grant and revocation are serialized. Never hold the gate during crypto.
            synchronized(policy){
                boolean saved=store.keys().contains(digest);
                if(!available(ip)||clock.now()-c.issued>=30_000
                        ||!policy.identify(ip,digest,saved))return null;
                // Downloading Connect may already have required an IP grant.
                // Keep showing the Mac code until its own key is remembered.
                return policy.active(ip)?(saved?"approved":"once"):"pending";
            }
        }catch(GeneralSecurityException|IllegalArgumentException invalid){return null;}
    }
    boolean remember(String ip,String expected){
        synchronized(policy){
            if(expected==null||!available(ip))return false;
            for(NetworkPolicy.Client c:policy.snapshot()){
                if(ip.equals(c.ip)&&expected.equals(c.mac)&&policy.set(ip,true)){
                    store.update(expected,true);
                    return true;
                }
            }
            return false;
        }
    }
    List<String> forget(String key){
        synchronized(policy){
            store.update(key,false);
            List<String> blocked=new ArrayList<>();
            for(NetworkPolicy.Client c:policy.snapshot())
                if(key.equals(c.mac)&&policy.set(c.ip,false))blocked.add(c.ip);
            return blocked;
        }
    }
    List<String> block(String ip){
        synchronized(policy){
            for(NetworkPolicy.Client c:policy.snapshot()){
                if(ip.equals(c.ip)){
                    if(c.mac!=null)return forget(c.mac);
                    if(policy.set(ip,false))return Collections.singletonList(ip);
                }
            }
            return Collections.emptyList();
        }
    }
}
