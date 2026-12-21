package ai.twolab.relay;

import java.net.*;
import java.util.*;

public class ApprovalCodeTest {
    static long now;
    public static void main(String[] args)throws Exception{
        NetworkPolicy policy=new NetworkPolicy((Inet4Address)InetAddress.getByName("192.168.49.1"),24,()->now);
        String ip="192.168.49.10",a="a",b="b";
        policy.status(ip,true);
        assert policy.identify(ip,a,false);
        assert policy.identify(ip,b,false);
        assert !policy.approve(ip,a) : "stale visible Mac key granted a different Mac";
        assert !policy.approve(ip,null) : "IP-only button changed to Mac while visible";
        assert policy.approve(ip,b);
        assert policy.active(ip);
        assert !policy.identify(ip,a,false);
        assert policy.set(ip,false);
        assert !policy.approve(ip,b);
        assert policy.unblock(ip) && !policy.active(ip);
        assert !policy.unblock(ip);
        assert policy.identify(ip,b,true) && !policy.active(ip);
        assert policy.approve(ip,b) && policy.approvedKey(ip,b);
        ApprovalCode c=new ApprovalCode(()->now);
        assert c.display()==null;
        c.start();
        String first=c.display();
        assert first.matches("[0-9]{6}");
        now=29999;
        assert first.equals(c.display());
        now=30000;
        String next=c.display();
        assert !first.equals(next);
        assert c.claim(first) && !c.claim(first) && c.display()==null;
        c.start();
        String fresh=c.display();
        now+=60000;
        assert !c.claim(fresh);
        for(int i=0;i<5;i++)assert c.allowAttempt();
        assert !c.allowAttempt();
        c.stop();
        c.start();
        assert !c.allowAttempt();
        now+=60000;
        assert c.allowAttempt();
        c.stop();
        assert !c.allowAttempt() && c.display()==null;
        System.out.println("Approval PASS: changed row, one tap, rotation, expiry, single use and bounded attempts");
    }
}
