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
        SessionMeter none=new SessionMeter(p,0);
        if(!none.unmetered()||meter.unmetered()||none.reserve(65536)!=65536||none.remaining()!=-1||none.exhausted())throw new AssertionError();
        SessionMeter packets=new SessionMeter(p,1);
        if(!none.reservePacket(65000)||none.remaining()!=-1||packets.reservePacket(-1))throw new AssertionError();
        ExecutorService writers=Executors.newFixedThreadPool(8);
        AtomicLong spent=new AtomicLong();
        for(int i=0;i<24;i++)writers.execute(()->{
            while(packets.reservePacket(65507))spent.addAndGet(65507);
        });
        writers.shutdown();
        if(!writers.awaitTermination(10,TimeUnit.SECONDS)||spent.get()!=15L*65507
                ||packets.remaining()!=1_000_000L-spent.get())throw new AssertionError();
        int last=(int)packets.remaining();
        if(packets.reservePacket(last+1)||packets.reserve(last)!=last||!packets.exhausted()
                ||packets.reservePacket(1))throw new AssertionError();
        System.out.println("SessionMeter PASS: 24 clients, shared limit, indivisible packets, extension, default unlimited");
    }
}
