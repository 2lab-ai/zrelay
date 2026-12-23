package ai.twolab.relay;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

public final class NetworkPolicyTest {
    static void check(boolean ok){if(!ok)throw new AssertionError();}

    private static void untimedTraffic() throws Exception {
        int[] reads={0};
        NetworkPolicy p=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->++reads[0]);
        String ip="192.168.49.2";
        check(!p.allowed(ip)&&p.set(ip,true));
        int before=reads[0];
        for(int i=0;i<10000;i++){
            check(p.allowed(ip)&&p.active(ip));
            p.bytes(ip,100,200);
        }
        NetworkPolicy.Client client=p.snapshot().get(0);
        check(reads[0]==before&&client.tx==1_000_000&&client.rx==2_000_000);
        check(p.set(ip,false)&&!p.allowed(ip)&&!p.active(ip));
    }

    private static void recheck() throws Exception {
        long[] now={0};
        NetworkPolicy p=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->now[0],1);
        String a="192.168.49.2", b="192.168.49.3", c="192.168.49.4", d="192.168.49.5";
        for (String ip:new String[]{a,b,c}) check(!p.allowed(ip)&&p.set(ip,true));
        p.bytes(a,4,7);
        now[0]=59_000;
        p.setChecking(true);
        check(!p.local(a)&&!p.local(a,8999)&&!p.allowed(a)&&!p.allowed(b));
        check(p.status(a,false)==LocalProxy.State.BLOCKED);
        check(p.active(a)&&p.active(c)&&!p.active(d));
        check(p.status(d,true)==LocalProxy.State.BLOCKED&&p.snapshot().size()==3);
        check(!p.set(b,true)&&p.set(c,false)&&!p.set(c,true));
        p.bytes(a,1,2);
        now[0]=60_000;
        check(p.active(a)&&!p.active(b)&&!p.active(c));
        check(p.expire().equals(java.util.Collections.singletonList(b)));
        p.setChecking(false);
        NetworkPolicy.Client live=p.snapshot().get(0);
        check(live.tx==5&&live.rx==9&&live.touched==59_000);
        check(p.local(a)&&p.allowed(a)&&p.status(b,false)==LocalProxy.State.PENDING);
        check(p.status(c,false)==LocalProxy.State.BLOCKED&&p.status(d,false)==LocalProxy.State.EXPIRED);
        p.setChecking(true);
        p.close();
        p.setChecking(false);
        check(!p.local(a)&&!p.allowed(a)&&!p.set(a,true)&&p.snapshot().isEmpty());
    }

    /** Requests, answers, expiry and removal all reach the listener that raises the notification. */
    private static void events() throws Exception {
        long[] now={0};
        int[] seen={0};
        String laptop="192.168.49.2", phone="192.168.49.3", key="00112233445566778899aabbccddeeff";
        NetworkPolicy p=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->now[0],1);
        p.onChange(()->seen[0]++);
        p.status(phone,false);
        check(seen[0]==0); // A status check registers nobody.
        p.status(phone,true);
        p.status(phone,true);
        check(seen[0]==1); // One request, one event.
        check(p.approve(phone,null)&&seen[0]==2);
        now[0]=60_000;
        check(p.expire().size()==1&&seen[0]==3); // An expired approval asks again.
        now[0]=240_000;
        p.expire();
        check(p.snapshot().isEmpty()&&seen[0]==4); // An abandoned request leaves the screen.
        p.status(laptop,true);
        check(p.identify(laptop,key,false,true)&&seen[0]==6);
        check(p.approve(laptop,key)&&seen[0]==7);
        check(p.set(laptop,false)&&seen[0]==8);
        check(p.unblock(laptop)&&seen[0]==9);
    }

    private static void sockets() throws Exception {
        Inet4Address loop=(Inet4Address)InetAddress.getByName("127.0.0.1");
        String ip="192.168.49.2";
        NetworkPolicy p=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->0);
        check(!p.allowed(ip)&&p.set(ip,true));
        // Map this loopback client to a private test address at the policy boundary.
        CountDownLatch admitted=new CountDownLatch(1);
        AtomicInteger waitingPort=new AtomicInteger(), dials=new AtomicInteger();
        LocalProxy.Gate gate=new LocalProxy.Gate(){
            public boolean local(String peer){return "127.0.0.1".equals(peer)&&p.local(ip);}
            public boolean local(String peer,int port){
                boolean ok=local(peer);
                if(ok&&port==waitingPort.get())admitted.countDown();
                return ok;
            }
            public LocalProxy.State status(String peer,boolean register){return p.status(ip,register);}
            public boolean allowed(String peer){return p.allowed(ip);}
            public void bytes(String peer,long up,long down){p.bytes(ip,up,down);}
        };
        try(ServerSocket origin=new ServerSocket(0,8,loop)){
            origin.setSoTimeout(3000);
            LocalProxy proxy=new LocalProxy(loop,0,gate,(host,port)->{
                dials.incrementAndGet();
                return new Socket(loop,origin.getLocalPort());
            });
            try(Socket client=new Socket(loop,proxy.port())){
                check(proxy.isListening());
                client.setSoTimeout(3000);
                byte[] request="CONNECT test.invalid:443 HTTP/1.1\r\nHost: test.invalid:443\r\n\r\n"
                        .getBytes(StandardCharsets.US_ASCII);
                client.getOutputStream().write(request);
                BufferedReader reply=new BufferedReader(new InputStreamReader(client.getInputStream(),StandardCharsets.US_ASCII));
                check(reply.readLine().startsWith("HTTP/1.1 200 ")&&reply.readLine().isEmpty());
                try(Socket remote=origin.accept(); Socket delayed=new Socket()){
                    remote.setSoTimeout(3000);
                    delayed.bind(new InetSocketAddress(loop,0));
                    waitingPort.set(delayed.getLocalPort());
                    delayed.connect(new InetSocketAddress(loop,proxy.port()),3000);
                    delayed.setSoTimeout(3000);
                    check(admitted.await(3,TimeUnit.SECONDS));
                    p.setChecking(true);
                    delayed.getOutputStream().write(("GET /proxy.pac HTTP/1.1\r\nHost: 127.0.0.1:"+
                            proxy.port()+"\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
                    check(delayed.getInputStream().read()==-1);
                    try(Socket fresh=new Socket(loop,proxy.port())){
                        fresh.setSoTimeout(3000);
                        try{
                            fresh.getOutputStream().write(request);
                            check(fresh.getInputStream().read()==-1);
                        }catch(SocketException reset){ /* Rejection before reading can reset the socket. */ }
                    }
                    check(dials.get()==1&&proxy.isListening());
                    client.getOutputStream().write(42);
                    check(remote.getInputStream().read()==42);
                    remote.getOutputStream().write(43);
                    check(reply.read()==43);
                    p.setChecking(false);
                    check(p.allowed(ip));
                }
            } finally { proxy.close(); }
            check(!proxy.isListening());
        }
    }

    public static void main(String[] args) throws Exception{
        untimedTraffic();
        recheck();
        events();
        sockets();
        for(String a:new String[]{"0.0.0.0","0.0.0.1","127.1.2.3","192.168.1.42","172.16.0.5","169.254.169.254","224.0.0.1","10.9.8.7","100.64.0.1","198.19.0.1","192.0.2.1","203.0.113.1","::1","::ffff:127.0.0.1","fe80::1","ff02::2","fd00::a","2001:db8::1","2002:7f00:1::","64:ff9b::7f00:1"}){
            check(!NetworkPolicy.publicIP(InetAddress.getByName(a)));
        }
        for(String a:new String[]{"1.1.1.1","8.8.8.8","2606:4700:4700::1111"})
            check(NetworkPolicy.publicIP(InetAddress.getByName(a)));
        long[] time={0};
        NetworkPolicy p=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.8.147"),24,()->time[0],15);
        String a="192.168.8.2",b="192.168.8.3",c="192.168.8.4";
        for(String x:new String[]{"192.168.8.0","192.168.8.255","192.168.8.147","192.168.7.2","192.168.8.02","::1","no"})check(!p.allowed(x));
        check(p.snapshot().isEmpty()&&!p.set(a,true));
        check(!p.allowed(a)&&!p.allowed(b)&&!p.allowed(c));
        check(p.set(a,true)&&p.set(b,true)&&p.set(c,true));
        p.bytes(a,123,321);check(p.snapshot().get(0).rx==321);
        check(p.set(a,false)&&!p.allowed(a)&&p.set(c,true));
        time[0]+=15L*60_000;check(!p.allowed(c)&&p.expire().size()==2);
        check(p.set(b,true)&&p.allowed(b));p.close();check(!p.allowed(b)&&p.snapshot().isEmpty());
        NetworkPolicy open=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.8.147"),24,()->time[0],1);
        check(open.status(a,false)==LocalProxy.State.EXPIRED&&open.snapshot().isEmpty());
        check(open.status("192.168.7.2",true)==LocalProxy.State.BLOCKED&&open.snapshot().isEmpty());
        for(int i=1;i<=24;i++){
            String ip="192.168.8."+i;
            check(open.status(ip,true)==LocalProxy.State.PENDING);
        }
        check(open.snapshot().size()==24);
        for(int i=1;i<=24;i++)check(open.set("192.168.8."+i,true));
        time[0]+=59_999;
        check(open.status(a,true)==LocalProxy.State.APPROVED);
        check(open.status(a,false)==LocalProxy.State.APPROVED);
        check(open.allowed(b));
        time[0]++;
        check(open.status(a,false)==LocalProxy.State.PENDING);
        check(open.expire().size()==23&&open.allowed(b));
        check(open.set(c,false)&&open.status(c,true)==LocalProxy.State.BLOCKED);
        time[0]+=180_000;
        check(open.expire().size()==1&&open.status(a,false)==LocalProxy.State.EXPIRED);
        check(open.status(c,false)==LocalProxy.State.BLOCKED);
        open.close();
        NetworkPolicy stable=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.8.147"),24,()->time[0]);
        check(!stable.allowed(a)&&stable.set(a,true)&&!stable.allowed(b));
        time[0]+=7L*24*60*60_000;
        check(stable.status(a,false)==LocalProxy.State.APPROVED);
        check(stable.expire().isEmpty()&&stable.allowed(a));
        check(stable.status(b,false)==LocalProxy.State.EXPIRED);
        check(stable.set(a,false)&&!stable.allowed(a));
        stable.close();
        check(!stable.allowed(a));
        for(int minutes:new int[]{-1,1441}){
            try {
                new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.8.147"),24,()->0L,minutes);
                throw new AssertionError("Invalid timeout");
            } catch(IllegalArgumentException expected){}
        }
        System.out.println("NetworkPolicy PASS: subnet, 24 concurrent approvals, idle expiration, revocation, live tunnel during interface recheck");
    }
}
