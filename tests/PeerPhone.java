package ai.twolab.relay;
import java.net.*;
import java.io.IOException;
import java.nio.file.*;
public final class PeerPhone {
  public static void main(String[] args) throws Exception {
    Inet4Address phone = (Inet4Address)InetAddress.getByName("192.168.49.1");
    InetAddress remote = InetAddress.getByName("192.0.2.2");
    LocalProxy.Gate gate = new LocalProxy.Gate(){
      public boolean local(String peer){return peer.equals("192.168.49.2");}
      public LocalProxy.State status(String peer, boolean register){return local(peer)?LocalProxy.State.APPROVED:null;}
      public boolean allowed(String peer){return local(peer);}
      public void bytes(String peer,long up,long down){}
    };
    try(LocalProxy relay = new LocalProxy(phone, 13128,gate,(host,port)->{
      if(!"192.0.2.2".equals(host))throw new IOException("fixture destination only");
      System.out.println("TCP to test peer network "+port);
      return new Socket(remote,port);
    }, false,true,false,64,null,ConnectDownloads.NONE,true,(host,port)->{
      if(!"192.0.2.2".equals(host))throw new IOException("fixture destination only");
      System.out.println("UDP to test peer network "+port);
      return new LocalProxy.UdpEndpoint(new DatagramSocket(),new InetSocketAddress(remote,port));
    },host->{throw new IOException("no outer echo");})){
       Files.createFile(Paths.get(System.getenv("LAB"),"phone"));
       Thread.sleep(140000);
    }
  }
}
