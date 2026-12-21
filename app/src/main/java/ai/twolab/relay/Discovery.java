package ai.twolab.relay;

import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.os.SystemClock;
import java.io.*;
import java.net.*;
import java.security.*;
import java.security.spec.ECGenParameterSpec;
import java.util.concurrent.atomic.AtomicBoolean;

/** Listen on this reservation's IPv4 address and its directed broadcast only. */
final class Discovery implements Closeable {
    private static final String ALIAS="zrelay.discovery.v1";
    private static final int PORT=48787;
    final DiscoveryProof identity;
    private final NetworkPolicy policy;
    private final DatagramSocket unicast;
    private DatagramSocket broadcast;
    private final AtomicBoolean closed=new AtomicBoolean();
    private long second=-1;
    private int replies;
    final String code, session;

    private static synchronized KeyPair identity() throws GeneralSecurityException, IOException{
        KeyStore store=KeyStore.getInstance("AndroidKeyStore");
        store.load(null);
        if(store.containsAlias(ALIAS)){
            return new KeyPair(store.getCertificate(ALIAS).getPublicKey(),(PrivateKey)store.getKey(ALIAS,null));
        }
        KeyPairGenerator gen=KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC,"AndroidKeyStore");
        gen.initialize(new KeyGenParameterSpec.Builder(ALIAS,KeyProperties.PURPOSE_SIGN|KeyProperties.PURPOSE_VERIFY)
                .setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1"))
                .setDigests(KeyProperties.DIGEST_SHA256).build());
        return gen.generateKeyPair();
    }
    Discovery(Inet4Address ap,int prefix,NetworkPolicy gate,RelaySettings settings) throws IOException,GeneralSecurityException {
        identity=new DiscoveryProof(identity(),ap.getHostAddress(),settings.port,settings.openPage,settings.allApps());
        code=identity.code;session=identity.session;
        policy=gate;
        byte[] b=ap.getAddress();
        int mask=-1<<(32-prefix);
        for(int i=0;i<b.length;i++)b[i]|=(byte)(~mask>>>(24-i*8));
        unicast=new DatagramSocket(PORT,ap);
        try{
            broadcast=new DatagramSocket(PORT,InetAddress.getByAddress(b));
        }catch(IOException | SecurityException ignored){ /* Gateway discovery and -host still work. */ }
    }
    // Do not advertise until the per-session approval and proof handlers are ready.
    void start(){
        if(broadcast!=null)listen(broadcast);
        listen(unicast);
    }
    private synchronized boolean permit(){
        long now=SystemClock.elapsedRealtime()/1000;
        if(now!=second){second=now;replies=0;}
        return ++replies<=48;
    }
    byte[] respond(byte[] request, String approvedIp) throws GeneralSecurityException {
        if(closed.get()||!DiscoveryProof.valid(request,request.length)||!permit())return null;
        return identity.reply(request,request.length,approvedIp);
    }
    private void listen(DatagramSocket socket){
        Thread thread=new Thread(()->{
            byte[] buf=new byte[64];
            DatagramPacket incoming=new DatagramPacket(buf,buf.length);
            while(!closed.get()){
                try{
                    incoming.setLength(buf.length);
                    socket.receive(incoming);
                    if(!DiscoveryProof.valid(buf,incoming.getLength())||incoming.getPort()<1024
                            ||!policy.local(incoming.getAddress().getHostAddress())||!permit())continue;
                    byte[] out=identity.reply(buf,incoming.getLength());
                    unicast.send(new DatagramPacket(out,out.length,incoming.getAddress(),incoming.getPort()));
                }catch(SocketException e){if(socket.isClosed())return;}
                catch(IOException | GeneralSecurityException | RuntimeException e){if(closed.get())return;}
            }
        },"zRelay-discovery");
        thread.setDaemon(true);
        thread.start();
    }
    @Override public void close(){
        closed.set(true);
        unicast.close();
        if(broadcast!=null)broadcast.close();
    }
}
