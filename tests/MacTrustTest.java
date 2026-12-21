package ai.twolab.relay;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.spec.ECGenParameterSpec;
import java.util.*;

/** Real ECDSA and the production HTTP listener, with a synthetic AP address and clock. */
public final class MacTrustTest {
    private static final String A="192.168.49.2", B="192.168.49.3";
    private static final String SESSION="1234567890abcdef1234567890abcdef";
    private static final class Keys implements MacTrust.Store {
        final Set<String> saved=new HashSet<>();
        public Set<String> keys(){return saved;}
        public void update(String id,boolean remember){if(remember)saved.add(id);else saved.remove(id);}
    }
    private final Keys keys=new Keys();
    private final KeyPair pair;
    private final String digest;
    private NetworkPolicy policy;
    private SessionMeter meter;
    private MacTrust trust;
    private long now;
    MacTrustTest() throws Exception {
        KeyPairGenerator generator=KeyPairGenerator.getInstance("EC");
        generator.initialize(new ECGenParameterSpec("secp256r1"));
        pair=generator.generateKeyPair();
        byte[] hash=MessageDigest.getInstance("SHA-256").digest(pair.getPublic().getEncoded());
        digest=DiscoveryProof.hex(hash,32);
    }
    private void start() throws Exception {
        policy=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->now,1);
        meter=new SessionMeter(policy,1);
        trust=new MacTrust(SESSION,policy,meter,keys,()->now);
    }
    private static String sign(KeyPair pair,String ip,String nonce,String session) throws Exception {
        Signature s=Signature.getInstance("SHA256withECDSA");
        s.initSign(pair.getPrivate());
        s.update(("zRelay-Mac-1 "+nonce+" "+session+" "+ip).getBytes(StandardCharsets.UTF_8));
        return nonce+"."+Base64.getEncoder().encodeToString(pair.getPublic().getEncoded())
                +"."+Base64.getEncoder().encodeToString(s.sign());
    }
    private String boundSign(DiscoveryProof identity,boolean temporary) throws Exception {
        String nonce=trust.request(A,"/mac-challenge",null);
        String request="abcdefabcdefabcdefabcdefabcdefab";
        String prefix=temporary?"zRelay-Connect-2 ":"zRelay-Mac-2 ";
        Signature s=Signature.getInstance("SHA256withECDSA");
        s.initSign(pair.getPrivate());
        s.update((prefix+nonce+" "+identity.session+" "+A+" "+request+" "+identity.fingerprint)
                .getBytes(StandardCharsets.US_ASCII));
        return nonce+"."+request+"."+Base64.getEncoder().encodeToString(pair.getPublic().getEncoded())
                +"."+Base64.getEncoder().encodeToString(s.sign());
    }
    private String login(String ip) throws Exception {
        policy.status(ip,true);
        return trust.respond(ip,sign(pair,ip,trust.respond(ip,null),SESSION));
    }
    private void policyTests() throws Exception {
        start();
        policy.status(A,true);
        assert policy.approve(A,null)&&"pending".equals(login(A))&&keys.saved.isEmpty();
        assert policy.active(A)&&!meter.full(A);
        assert trust.remember(A,digest)&&"approved".equals(login(A));
        keys.saved.clear();
        start();
        assert trust.respond(A,null)==null;
        policy.status(A,true);
        String nonce=trust.respond(A,null);
        assert nonce.matches("[0-9a-f]{32}");
        assert trust.respond(A,sign(pair,B,nonce,SESSION))==null;
        assert trust.respond(A,sign(pair,A,nonce,SESSION))==null;
        assert trust.respond(A,sign(pair,A,trust.respond(A,null),"bad-session"))==null;
        nonce=trust.respond(A,null);
        now+=30000;
        assert trust.respond(A,sign(pair,A,nonce,SESSION))==null;
        assert !policy.active(A)&&keys.saved.isEmpty();
        assert "pending".equals(login(A));
        assert digest.equals(policy.snapshot().get(0).mac);
        assert MacTrust.code(digest).matches("[0-9A-F]{4}(-[0-9A-F]{4}){2}");
        assert !trust.remember(A,digest+"0");
        assert policy.set(A,true)&&"once".equals(login(A))&&keys.saved.isEmpty();
        assert trust.remember(A,digest)&&keys.saved.equals(Collections.singleton(digest));
        assert "pending".equals(login(B));
        policy.close();
        assert trust.respond(A,null)==null&&!trust.remember(A,digest);
        start();
        assert !policy.allowed(B)&&"approved".equals(login(B));
        meter.bytes(B,120,150);
        now+=59_999;
        assert "approved".equals(login(B));
        now++;
        assert "pending".equals(login(B))&&!policy.active(B);
        assert policy.expire().equals(Collections.singletonList(B));
        assert "pending".equals(login(B))&&"pending".equals(login(A));
        assert meter.total()==270;
        assert policy.set(B,true)&&trust.block(B).contains(B);
        assert !policy.active(B)&&keys.saved.isEmpty()&&trust.respond(B,null)==null;
        start();
        assert "pending".equals(login(A))&&trust.remember(A,digest);
        assert trust.forget(digest).contains(A)&&!policy.active(A);
        start();
        assert "pending".equals(login(A));
        policy.setChecking(true);
        assert !trust.remember(A,digest)&&trust.respond(A,null)==null;
        policy.setChecking(false);
        assert meter.reserve(1_000_000)==1_000_000;
        assert !trust.remember(A,digest)&&trust.respond(A,null)==null;
        start();
        policy.status(A,true);
        for(int i=0;i<24;i++)assert trust.respond(A,null)!=null;
        assert trust.respond(A,null)==null;
    }
    private static String request(LocalProxy listener,String first,String fields,int status) throws Exception {
        try(Socket s=new Socket("127.0.0.1",listener.port())){
            s.setSoTimeout(3000);
            String wire=first+" HTTP/1.1\r\nHost: 127.0.0.1:"+listener.port()+"\r\n"+fields+"\r\n";
            s.getOutputStream().write(wire.getBytes(StandardCharsets.US_ASCII));
            ByteArrayOutputStream out=new ByteArrayOutputStream();
            byte[] bytes=new byte[4096];
            int n;
            while((n=s.getInputStream().read(bytes))!=-1)out.write(bytes,0,n);
            String result=out.toString("US-ASCII");
            assert result.startsWith("HTTP/1.1 "+status+" "):result;
            return result.split("\r\n\r\n",2)[1];
        }
    }
    private void sockets() throws Exception {
        LocalProxy.Gate gate=new LocalProxy.Gate(){
            public boolean local(String ip){return policy.local(A);}
            public LocalProxy.State status(String ip,boolean register){return policy.status(A,register);}
            public boolean allowed(String ip){return policy.allowed(A);}
            public void bytes(String ip,long up,long down){meter.bytes(A,up,down);}
        };
        Inet4Address loop=(Inet4Address)InetAddress.getByName("127.0.0.1");
        for(boolean full:new boolean[]{false,true}){
            start();
            LocalProxy proxy=new LocalProxy(loop,0,gate,(h,p)->{throw new AssertionError();},
                    true,true,false,LocalProxy.DEFAULT_SESSIONS,null,ConnectDownloads.NONE,full,null,null);
            try{
                proxy.setMacResponder((ip,header)->trust.respond(A,header));
                request(proxy,"GET /mac-challenge","",403);
                request(proxy,"GET /","",200);
                if(!full){request(proxy,"GET /mac-challenge","",403);continue;}
                String challenge=request(proxy,"GET /mac-challenge","",200);
                assert challenge.matches("[a-f0-9]{32}");
                String header="X-ZRelay-Login: "+sign(pair,A,challenge,SESSION)+"\r\n";
                String fields="Content-Length: 0\r\n"+header;
                request(proxy,"POST /mac-login",header,400);
                request(proxy,"POST /mac-login",fields+header,400);
                request(proxy,"POST /mac-login","Content-Length: 1\r\n"+header,400);
                request(proxy,"GET /mac-login",fields,400);
                request(proxy,"POST /other",fields,400);
                assert "pending".equals(request(proxy,"POST /mac-login",fields,200));
                request(proxy,"POST /mac-login",fields,403);
                assert trust.remember(A,digest);
                challenge=request(proxy,"GET /mac-challenge","",200);
                fields="Content-Length: 0\r\nX-ZRelay-Login: "+sign(pair,A,challenge,SESSION)+"\r\n";
                assert "approved".equals(request(proxy,"POST /mac-login",fields,200));
                trust.block(A);
                request(proxy,"GET /mac-challenge","",403);
            }finally{proxy.close();}
        }
    }
    private void temporaryConnect() throws Exception {
        start();
        keys.saved.clear();
        KeyPairGenerator generator=KeyPairGenerator.getInstance("EC");
        generator.initialize(new ECGenParameterSpec("secp256r1"));
        DiscoveryProof identity=new DiscoveryProof(generator.generateKeyPair(),"192.168.49.1",8787,false,true);
        trust=new MacTrust(identity,policy,meter,keys,()->now);
        policy.status(A,true);
        NetworkPolicy.Client initial=policy.snapshot().get(0);
        String connect="/connect-approve", mac="/mac-approve";
        assert trust.request(A,mac,boundSign(identity,true))==null;
        assert trust.request(A,connect,boundSign(identity,false))==null;
        assert policy.matches(initial);
        String credential=boundSign(identity,true);
        assert trust.request(A,connect,credential).startsWith("pending.");
        assert trust.request(A,connect,credential)==null;
        NetworkPolicy.Client row=policy.snapshot().get(0);
        assert row.temporary&&!row.keyGrant&&row.mac.equals(digest)&&row.requestId!=initial.requestId;
        assert !policy.matches(initial)&&!trust.remember(A,digest)&&keys.saved.isEmpty();
        assert trust.request(A,mac,boundSign(identity,false))==null;
        assert policy.matches(row)&&policy.approve(A,digest);
        assert trust.request(A,connect,boundSign(identity,true)).startsWith("once.");
        assert !trust.remember(A,digest)&&keys.saved.isEmpty();
        assert policy.approvedKey(A,digest,true)&&!policy.approvedKey(A,digest,false);
        assert trust.request(A,mac,boundSign(identity,false))==null;
        assert trust.respond(A,sign(pair,A,trust.respond(A,null),identity.session))==null;
        assert !policy.identify(A,"another-key",true,false)&&policy.approvedKey(A,digest,true);
        now+=60_000;
        assert policy.expire().contains(A);
        assert trust.request(A,connect,boundSign(identity,true)).startsWith("pending.");
        assert !meter.full(A)&&!trust.remember(A,digest);
        assert trust.block(A).contains(A)&&policy.unblock(A);
        assert !policy.snapshot().get(0).temporary;

        // A pre-existing saved digest must never authorize a temporary login.
        start();
        trust=new MacTrust(identity,policy,meter,keys,()->now);
        keys.saved.add(digest);
        policy.status(A,true);
        assert policy.approve(A,null);
        assert trust.request(A,connect,boundSign(identity,true)).startsWith("pending.");
        assert !meter.full(A)&&!trust.remember(A,digest);
        assert policy.approve(A,digest);
        assert trust.request(A,connect,boundSign(identity,true)).startsWith("once.");
        assert trust.block(A).contains(A)&&keys.saved.contains(digest);
        start();
        trust=new MacTrust(identity,policy,meter,keys,()->now);
        policy.status(A,true);
        assert trust.request(A,mac,boundSign(identity,false)).startsWith("approved.");
        assert trust.request(A,connect,boundSign(identity,true))==null;
        assert policy.approvedKey(A,digest,false)&&!policy.approvedKey(A,digest,true);
    }
    public static void main(String[] args)throws Exception {
        MacTrustTest t=new MacTrustTest();
        t.policyTests();
        t.sockets();
        t.temporaryConnect();
        System.out.println("Mac trust PASS: signed session/IP, temporary Connect role, replay, consent, reconnect, revoke, idle, quota, HTTP framing");
    }
}
