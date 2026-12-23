package ai.twolab.relay;
import java.net.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicLong;
public final class SessionMeterTest {
    // The home screen shows the last minute. It comes from traffic that the relay carries anyway.
    private static void recent(){
        SessionMeter.Recent r=new SessionMeter.Recent();
        long t=1_000_000;
        assert r.reply(t)==0 : "nothing is known yet";
        for(int s=0;s<100;s++){r.bytes(s,2*s,t+s*1000+10);r.bytes(0,1,t+s*1000+900);}
        long[][] flow=r.flow(t+100*1000);
        assert flow[0].length==60 && flow[0][59]==2*99+1 && flow[1][59]==99 && flow[0][0]==2*40+1 && flow[1][0]==40;
        flow=r.flow(t+102*1000+500);
        assert flow[0][59]==0 && flow[0][58]==0 && flow[0][57]==2*99+1 : "a pause moves on";
        assert r.flow(t+500_000)[0][59]==0 && r.flow(t+500_000)[0][0]==0;

        r=new SessionMeter.Recent();
        for(int ms:new int[]{40,2000,60,50,45})r.answered(ms*1_000_000L,t);
        assert r.reply(t)==50 : "one slow site does not count";
        assert r.reply(t+29_000)==50 && r.reply(t+31_000)==0;
        r.asked(t+39_000);r.asked(t+39_000);
        assert r.reply(t+44_500)==0 : "one dead site is not a dead internet";
        for(int i=0;i<2;i++)r.heard();
        for(int i=0;i<3;i++)r.asked(t+40_000);
        assert r.reply(t+44_000)==0 && r.reply(t+45_500)==SessionMeter.Recent.NONE : "five seconds without any answer";
        r.bytes(0,10,t+46_000);
        assert r.reply(t+46_001)==0 : "anything that arrives is an answer";
        for(int i=0;i<3;i++)r.asked(t+50_000);r.bytes(500,0,t+51_000);
        assert r.reply(t+56_000)==SessionMeter.Recent.NONE : "sent data is no answer";
        assert r.reply(t+81_000)==0 : "nobody asks any more";
        for(int i=0;i<3;i++)r.asked(t+120_000);
        assert r.reply(t+120_100)==0 : "a new question gets its own five seconds";
        for(int i=0;i<3;i++)r.heard();
        assert r.reply(t+126_000)==0 : "a connection that opens is an answer without a time";
        for(int i=0;i<4;i++){r.asked(t+200_000+i*1000);r.heard();r.asked(t+200_050+i*1000);}
        assert r.reply(t+204_000)==0 && r.reply(t+206_000)==SessionMeter.Recent.NONE : "connections open, but no data ever comes";
        r.bytes(0,10,t+206_500);
        for(int i=0;i<2;i++)r.answered(3_000_000_000L,t+60_000);
        assert r.reply(t+60_001)==0 : "two slow sites are not a slow internet";
        r.asked(t+90_000);for(int i=0;i<3;i++)r.answered(30_000_000L,t+90_030);for(int i=0;i<3;i++)r.asked(t+99_000);
        assert r.reply(t+100_000)==30 && r.reply(t+104_500)==SessionMeter.Recent.NONE : "old answers do not hide a break";
    }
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
        if(!none.unmetered()||meter.unmetered()||none.reserve(65536)!=65536||none.remaining()!=-1||none.exhausted())throw new AssertionError();
        recent();
        // A phone that slept shows nothing from before as if it were now.
        long[] clock={1_000_000};
        SessionMeter slept=new SessionMeter(p,0,()->clock[0]);
        slept.bytes("192.168.1.2",500,900);for(int i=0;i<3;i++)slept.answered(48_000_000L);
        clock[0]+=1000;
        assert slept.recent.flow(slept.now())[0][59]==900 && slept.recent.reply(slept.now())==48;
        clock[0]+=3_600_000;
        assert slept.recent.flow(slept.now())[0][59]==0 && slept.recent.flow(slept.now())[0][0]==0 && slept.recent.reply(slept.now())==0;
        System.out.println("SessionMeter PASS: 24 clients, shared limit, extension, default unlimited");
    }
}
