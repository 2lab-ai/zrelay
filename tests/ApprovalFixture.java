package ai.twolab.relay;

import java.io.BufferedReader;
import java.io.DataOutputStream;
import java.io.InputStreamReader;
import java.lang.reflect.Field;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.spec.ECGenParameterSpec;
import java.util.HashSet;
import java.util.Set;

/** The private child-process pipes stand in for taps and the phone display. */
public final class ApprovalFixture implements AutoCloseable {
    private static final String PEER="127.0.0.1";
    private static final String AP="192.168.169.17";
    private final KeyPair key;
    private volatile long now;
    private final MacTrust.Store saved=new MacTrust.Store(){
        private final Set<String> values=new HashSet<>();
        public Set<String> keys(){return values;}
        public void update(String id,boolean remember){
            if(remember)values.add(id);
            else values.remove(id);
        }
    };
    private NetworkPolicy policy;
    private LocalProxy relay;
    private MacTrust trust;

    private ApprovalFixture() throws Exception {
        KeyPairGenerator generator=KeyPairGenerator.getInstance("EC");
        generator.initialize(new ECGenParameterSpec("secp256r1"));
        key=generator.generateKeyPair();
    }

    private int session() throws Exception {
        close();
        policy=new NetworkPolicy((Inet4Address)InetAddress.getByName(AP),24,()->now);
        // Test-only subnet adapter. Production rejects loopback APs. Remap
        // only this fixture's AP to 127.0.0.2 so the real policy, MacTrust
        // and discovery signer see the exact TCP peer used by Go.
        Field host=NetworkPolicy.class.getDeclaredField("host");
        host.setAccessible(true);
        host.setInt(policy,0x7f000002);
        if(!policy.local(PEER)||policy.local("127.0.0.2"))throw new AssertionError("bad fixture subnet");
        SessionMeter meter=new SessionMeter(policy,0);
        relay=new LocalProxy((Inet4Address)InetAddress.getByName(PEER),0,meter,
                (h,p)->{throw new AssertionError("unexpected uplink");},
                true,true,false,16,null,ConnectDownloads.NONE,true,null,null,new MuxServer.Connector(){
                    public java.nio.channels.SocketChannel tcp(InetAddress ip,int port){throw new AssertionError();}
                    public MuxServer.UdpRoute udp(InetAddress ip,int port){throw new AssertionError();}
                });
        DiscoveryProof identity=new DiscoveryProof(key,AP,relay.port(),false,true);
        trust=new MacTrust(identity,policy,meter,saved,()->now);
        relay.setMacResponder(trust);
        relay.setDiscoveryResponder((request,ip)->identity.reply(request,request.length,ip));
        return relay.port();
    }

    private int command(String line) throws Exception {
        String[] fields=line.split(" ");
        switch(fields[0]){
            case "session": return session();
            case "advance": now+=Long.parseLong(fields[1]);return 1;
            case "open": trust.codes.start(); // fall through to read the phone display
            case "display": return Integer.parseInt(trust.codes.display());
            case "saved": return saved.keys().size();
            case "ip": policy.status(PEER,true); return policy.approve(PEER,null) ? 1 : 0;
            case "deny": return trust.block(PEER).contains(PEER)?1:0;
            case "allow":
            case "connect-allow":
            case "remember":
                for(NetworkPolicy.Client c:policy.snapshot()){
                    if(PEER.equals(c.ip)&&c.mac!=null&&MacTrust.code(c.mac).equals(fields[1])){
                        if("remember".equals(fields[0]))return trust.remember(c.ip,c.mac)?1:0;
                        boolean connect="connect-allow".equals(fields[0]);
                        return c.temporary==connect&&policy.approve(c.ip,c.mac)?1:0;
                    }
                }
                return 0;
            default: throw new AssertionError("invalid fixture command");
        }
    }

    public void close(){
        if(relay!=null)relay.close();
        if(policy!=null)policy.close();
    }

    public static void main(String[] args)throws Exception {
        try(ApprovalFixture f=new ApprovalFixture();
            BufferedReader in=new BufferedReader(new InputStreamReader(System.in,StandardCharsets.US_ASCII));
            DataOutputStream out=new DataOutputStream(System.out)){
            String line;
            while((line=in.readLine())!=null){
                out.writeInt(f.command(line));
                out.flush();
            }
        }
    }
}
