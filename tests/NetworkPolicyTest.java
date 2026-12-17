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
        NetworkPolicy p=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.8.147"),24,()->time[0]);
        String a="192.168.8.2",b="192.168.8.3",c="192.168.8.4";
        for(String x:new String[]{"192.168.8.0","192.168.8.255","192.168.8.147","192.168.7.2","192.168.8.02","::1","no"})check(!p.allowed(x));
        check(p.snapshot().isEmpty()&&!p.set(a,true));
        check(!p.allowed(a)&&!p.allowed(b)&&!p.allowed(c));
        check(p.set(a,true)&&p.set(b,true)&&!p.set(c,true));
        p.bytes(a,123,321);check(p.snapshot().get(0).rx==321);
        check(p.set(a,false)&&!p.allowed(a)&&p.set(c,true));
        time[0]+=NetworkPolicy.IDLE;check(!p.allowed(c)&&p.expire().size()==2);
        check(p.set(b,true)&&p.allowed(b));p.close();check(!p.allowed(b)&&p.snapshot().isEmpty());
        System.out.println("NetworkPolicy PASS: destinations, subnet, two clients, counters, revocation, timeout, close");
    }
}
