package ai.twolab.relay;
import java.net.*;
public class MacOrigins {
 static void check(String h) { if(!h.equals("192.0.2.82")&&!h.equals("2001:db8:92::82"))throw new AssertionError(h); }
 public static void main(String[] args)throws Exception{
  Inet4Address local=(Inet4Address)InetAddress.getByName("127.0.0.1");
  LocalProxy.Gate gate=new LocalProxy.Gate(){
   public boolean local(String p){return p.equals("127.0.0.1");}
   public LocalProxy.State status(String p,boolean a){return LocalProxy.State.APPROVED;}
   public boolean allowed(String p){return local(p);}
   public void bytes(String p,long up,long down){}
  };
  try(ServerSocket tcp=new ServerSocket(0,2,local);DatagramSocket udp=new DatagramSocket(0,local);
  LocalProxy proxy=new LocalProxy(local,0,gate,(h,p)->{
    check(h);assert p==22;
    return new Socket(local,tcp.getLocalPort());
   },false,true,false,16,null,ConnectDownloads.NONE,true,(h,p)->{
    check(h);assert p==443;
    return new LocalProxy.UdpEndpoint(new DatagramSocket(0,local),new InetSocketAddress(local,udp.getLocalPort()));
   },h->{check(h);return ()->12500L;})){
    System.out.println("127.0.0.1:"+proxy.port());System.out.flush();
    tcp.setSoTimeout(30000);udp.setSoTimeout(10000);
    for(int i=0;i<2;i++){
     byte[] bytes=new byte[65507];
     try(Socket s=tcp.accept()){
      s.setSoTimeout(5000);
      int n;while ((n=s.getInputStream().read(bytes))>=0)s.getOutputStream().write(bytes,0,n);
     }
     DatagramPacket pkt=new DatagramPacket(bytes,bytes.length);
     udp.receive(pkt);udp.send(pkt);
    }
    Thread.sleep(9000);
  }
 }
}
