package ai.twolab.relay;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.spec.ECGenParameterSpec;
import java.util.*;
public class MacWire {
 static final String AP="192.168.49.1", CLIENT="192.168.49.2", LOOP="127.0.0.1";
 static final class Keys implements MacTrust.Store {
  Set<String> ids = new HashSet<>();
  public Set<String> keys(){return ids;}
  public void update(String id, boolean add){if(add)ids.add(id);else ids.remove(id);}
 }
 static final Keys keys=new Keys();
 static Inet4Address ip(String s)throws Exception{return (Inet4Address) InetAddress.getByName(s);}
 static void write(String value){System.out.println(value);System.out.flush();}
 public static void main(String[] args)throws Exception {
  BufferedReader stdin=new BufferedReader(new InputStreamReader(System.in,StandardCharsets.US_ASCII));
  KeyPairGenerator generator=KeyPairGenerator.getInstance("EC");
  generator.initialize(new ECGenParameterSpec("secp256r1"));
  KeyPair pair=generator.generateKeyPair();
  while(true){
   NetworkPolicy policy=new NetworkPolicy(ip(AP),24,System::currentTimeMillis);
   SessionMeter meter=new SessionMeter(policy,1);
   LocalProxy.Gate gate=new LocalProxy.Gate(){
    public boolean local(String ip){return LOOP.equals(ip)&&policy.local(CLIENT);}
    public LocalProxy.State status(String ip,boolean register){return policy.status(CLIENT,register);}
    public boolean allowed(String ip){return policy.allowed(CLIENT);}
    public void bytes(String ip,long up,long down){meter.bytes(CLIENT,up,down);}
   };
   try(LocalProxy proxy=new LocalProxy(ip(LOOP),0,gate,(h,p)->{throw new AssertionError();},true,true,false,
        LocalProxy.DEFAULT_SESSIONS,null,ConnectDownloads.NONE,true,null,null)){
    DiscoveryProof discovery=new DiscoveryProof(pair,AP,proxy.port(),true,true);
    MacTrust trust=new MacTrust(discovery.session,policy,meter,keys,System::currentTimeMillis);
    proxy.setMacResponder((ip,header)->trust.respond(CLIENT,header));
    String nonce=stdin.readLine();if(nonce==null)return;
    byte[] query=("ZR1 "+nonce).getBytes(StandardCharsets.US_ASCII);
    write(new String(discovery.reply(query,query.length),StandardCharsets.US_ASCII));
    while(true){
      String action=stdin.readLine();
      if(action==null||"end".equals(action))return;
      if("new".equals(action))break;
      if("remember".equals(action)){
        String digest=policy.snapshot().get(0).mac;
        if(!trust.remember(CLIENT,digest))throw new AssertionError();
        write(MacTrust.code(digest));continue;
      }
      if("block".equals(action)){
        if(!trust.block(CLIENT).contains(CLIENT)||!keys.keys().isEmpty())throw new AssertionError();
        write("blocked");continue;
      }
      if("state".equals(action)){write(policy.status(CLIENT,false).name());continue;}
      throw new AssertionError();
    }
   }finally{policy.close();}
  }
 }
}
