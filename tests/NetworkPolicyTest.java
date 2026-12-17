package ai.twolab.relay;
import java.net.*;
public final class NetworkPolicyTest {
    static void check(boolean ok){if(!ok)throw new AssertionError();}
    public static void main(String[] args) throws Exception{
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
        System.out.println("NetworkPolicy PASS: subnet, 24 concurrent approvals, idle expiration despite polling, revocation");
    }
}
