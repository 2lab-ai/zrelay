package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.spec.X509EncodedKeySpec;
import java.util.*;

/** One signed discovery session. The only persistent value is SHA-256 of a user-approved SPKI. */
final class MacTrust implements LocalProxy.MacResponder {
    private enum Login { LEGACY, MAC, CONNECT }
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
    private final DiscoveryProof identity;
    final ApprovalCode codes;
    private final Map<String,Challenge> comparisons=new HashMap<>();
    private final NetworkPolicy policy;
    private final SessionMeter meter;
    private final Store store;
    private final NetworkPolicy.Clock clock;
    private final SecureRandom random=new SecureRandom();
    private final Map<String,Challenge> challenges=new HashMap<>();
    private long second=-1;
    private int issued;
    MacTrust(String session,NetworkPolicy policy,SessionMeter meter,Store store,NetworkPolicy.Clock clock){
        this(session,null,policy,meter,store,clock);
    }
    MacTrust(DiscoveryProof identity,NetworkPolicy policy,SessionMeter meter,Store store,NetworkPolicy.Clock clock){
        this(identity.session,identity,policy,meter,store,clock);
    }
    private MacTrust(String session,DiscoveryProof identity,NetworkPolicy policy,SessionMeter meter,Store store,NetworkPolicy.Clock clock){
        this.identity=identity;
        this.codes=new ApprovalCode(clock);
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
    @Override public String request(String ip,String path,String credential){
        if(credential==null||"/mac-login".equals(path))return respond(ip,credential);
        if(identity==null||!policy.local(ip)||meter.exhausted()||policy.status(ip,false)==LocalProxy.State.BLOCKED)return null;
        if("/mac-approve".equals(path))return login(ip,credential,Login.MAC);
        if("/connect-approve".equals(path))return login(ip,credential,Login.CONNECT);
        try{
            if("/pair-code".equals(path)){
                if(!credential.matches("[0-9a-f]{32}"))return null;
                if(codes.display()==null)return "expired";
                if(!codes.allowAttempt())return "limited";
                synchronized(comparisons){
                    long now=clock.now();
                    comparisons.values().removeIf(c->now-c.issued>=5_000);
                    comparisons.put(ip,new Challenge(credential,now));
                }
                String[] valid=codes.choices();
                return valid.length==0?"expired":identity.comparison(credential,ip,valid);
            }
            if(!"/pair-finish".equals(path)||!credential.matches("[0-9a-f]{32}\\.[0-9a-f]{64}"))return null;
            Challenge request;
            synchronized(comparisons){request=comparisons.remove(ip);}
            if(request==null||clock.now()-request.issued>=5_000||!credential.startsWith(request.nonce+"."))return "expired";
            byte[] provided=credential.substring(33).getBytes(StandardCharsets.US_ASCII);
            for(String code:codes.choices()){
                String statement="zRelay-Use-1 "+request.nonce+" "+session+" "+ip+" "+code;
                byte[] hash=MessageDigest.getInstance("SHA-256").digest(statement.getBytes(StandardCharsets.US_ASCII));
                if(MessageDigest.isEqual(provided,DiscoveryProof.hex(hash,32).getBytes(StandardCharsets.US_ASCII))
                        &&codes.claim(code))return identity.used(request.nonce,ip,code);
            }
            return "expired";
        }catch(GeneralSecurityException unavailable){return null;}
    }
    @Override public String respond(String ip,String credential){
        return login(ip,credential,Login.LEGACY);
    }
    private String login(String ip,String credential,Login kind){
        boolean bound=kind!=Login.LEGACY, temporary=kind==Login.CONNECT;
        if(!available(ip))return null;
        if(credential==null)return challenge(ip);
        Challenge c;
        synchronized(this){c=challenges.remove(ip);}
        if(c==null||clock.now()-c.issued>=30_000||credential.length()>(bound?288:256))return null;
        String[] parts=credential.split("\\.",-1);
        int offset=bound?2:1;
        if(parts.length!=offset+2||!parts[0].equals(c.nonce))return null;
        if(bound&&!parts[1].matches("[0-9a-f]{32}"))return null;
        try{
            byte[] spki=Base64.getDecoder().decode(parts[offset]);
            // DER id-ecPublicKey, namedCurve prime256v1, uncompressed 65-byte point.
            if(spki.length!=91||!DiscoveryProof.hex(spki,27).equals(
                    "3059301306072a8648ce3d020106082a8648ce3d03010703420004"))return null;
            PublicKey key=KeyFactory.getInstance("EC").generatePublic(new X509EncodedKeySpec(spki));
            Signature verifier=Signature.getInstance("SHA256withECDSA");
            verifier.initVerify(key);
            String domain=temporary?"zRelay-Connect-2 ":"zRelay-Mac-2 ";
            String message=bound?domain+c.nonce+" "+session+" "+ip+" "+parts[1]+" "+identity.fingerprint
                    :"zRelay-Mac-1 "+c.nonce+" "+session+" "+ip;
            verifier.update(message.getBytes(StandardCharsets.US_ASCII));
            if(!verifier.verify(Base64.getDecoder().decode(parts[offset+1])))return null;
            String digest=DiscoveryProof.hex(MessageDigest.getInstance("SHA-256").digest(spki),32);
            String state;
            // Key lookup, grant and revocation are serialized. Never hold the gate during crypto.
            synchronized(policy){
                boolean saved=!temporary&&store.keys().contains(digest);
                if(!available(ip)||clock.now()-c.issued>=30_000
                        ||!policy.identify(ip,digest,saved,temporary))return null;
                // A web grant used to download Connect does not approve a Mac key.
                boolean approved=policy.approvedKey(ip,digest,temporary);
                state=approved?(saved?"approved":"once"):"pending";
            }
            if(!bound)return state;
            String result=identity.grant(state,c.nonce,parts[1],ip,digest);
            if(!available(ip)||(!state.equals("pending")&&!policy.approvedKey(ip,digest,temporary)))return null;
            return result;
        }catch(GeneralSecurityException|IllegalArgumentException invalid){return null;}
    }
    boolean remember(String ip,String expected){
        synchronized(policy){
            if(expected==null||!available(ip))return false;
            for(NetworkPolicy.Client c:policy.snapshot()){
                if(ip.equals(c.ip)&&!c.temporary&&expected.equals(c.mac)&&policy.set(ip,true)){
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
                if(!c.temporary&&key.equals(c.mac)&&policy.set(c.ip,false))blocked.add(c.ip);
            return blocked;
        }
    }
    List<String> block(String ip){
        synchronized(policy){
            for(NetworkPolicy.Client c:policy.snapshot()){
                if(ip.equals(c.ip)){
                    if(c.mac!=null&&!c.temporary)return forget(c.mac);
                    if(policy.set(ip,false))return Collections.singletonList(ip);
                }
            }
            return Collections.emptyList();
        }
    }
}
