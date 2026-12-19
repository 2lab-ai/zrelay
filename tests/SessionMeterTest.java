package ai.twolab.relay;
import java.net.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicLong;
public final class SessionMeterTest {
    public static void main(String[] args)throws Exception{
        NetworkPolicy p=new NetworkPolicy((Inet4Address) InetAddress.getByName("192.168.1.1"),24,()->1);
        SessionMeter meter=new SessionMeter(p,1);
        AtomicLong sum=new AtomicLong();
        ExecutorService pool=Executors.newFixedThreadPool(16);
        for(int i=0;i<24;i++){
            final String ip="192.168.1."+(i+2);
            p.status(ip,true);if(!p.set(ip,true))throw new AssertionError();
            pool.execute(()->{int n;while((n=meter.reserve(7931))!=0){sum.addAndGet(n);meter.bytes(ip,n,0);}});
        }
        pool.shutdown();
        if(!pool.awaitTermination(10,TimeUnit.SECONDS)||meter.total()!=1_000_000L||sum.get()!=meter.total()
                ||!meter.exhausted()||meter.allowed("192.168.1.2"))throw new AssertionError();
        meter.addGB();
        if(!meter.allowed("192.168.1.2")||meter.remaining()!=1_000_000_000L)throw new AssertionError();
        SessionMeter packets=new SessionMeter(p,1);
        assert packets.reserve(999_998)==999_998;
        assert !packets.reservePacket(3) && packets.remaining()==2;
        assert packets.reservePacket(0) && packets.reservePacket(2) && packets.exhausted();
        assert !packets.reservePacket(0);
        SessionMeter none=new SessionMeter(p,0);
        NetworkPolicy idle=new NetworkPolicy((Inet4Address) InetAddress.getByName("192.168.1.1"),24,()->1,1);
        if(none.manualChecks()||!meter.manualChecks()||!new SessionMeter(idle,0).manualChecks())throw new AssertionError();
        if(!none.unmetered()||meter.unmetered()||none.reserve(65536)!=65536||none.remaining()!=-1||none.exhausted())throw new AssertionError();
        System.out.println("SessionMeter PASS: 24 clients, shared limit, extension, default unlimited");
    }
}
