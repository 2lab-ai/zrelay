package ai.twolab.relay;

import java.util.concurrent.atomic.AtomicLong;
import java.util.function.LongSupplier;

/** Reserve before each write so concurrent clients cannot spend the same last bytes. */
final class SessionMeter implements LocalProxy.Gate {
    private final LocalProxy.Gate gate;
    private final AtomicLong total=new AtomicLong();
    private final AtomicLong left;
    final Recent recent=new Recent();
    private final LongSupplier clock;
    long now(){return clock.getAsLong();}
    SessionMeter(LocalProxy.Gate gate,int megabytes){this(gate,megabytes,()->System.nanoTime()/1_000_000);}
    /** Milliseconds of a clock that goes on while the phone sleeps. */
    SessionMeter(LocalProxy.Gate gate,int megabytes,LongSupplier clock){
        this.gate=gate;
        this.clock=clock;
        left=new AtomicLong(megabytes==0?-1:megabytes*1_000_000L);
    }
    @Override public int reserve(int n){
        long value;
        do{
            value=left.get();
            if(value<0)return n;
            if(value==0)return 0;
        }while(!left.compareAndSet(value,Math.max(0L,value-n)));
        return (int)Math.min(value,n);
    }
    // A datagram cannot be shortened to spend the last bytes of a shared quota.
    @Override public boolean reservePacket(int n){
        long value;
        do{
            value=left.get();
            if(value<0)return true;
            if(value==0||n>value)return false;
        }while(!left.compareAndSet(value,value-n));
        return true;
    }
    @Override public void refundPacket(int n){if(left.get()>=0)left.addAndGet(n);}
    @Override public boolean unmetered(){return left.get()<0;}
    @Override public boolean exhausted(){return left.get()==0;}
    long remaining(){return left.get();}
    long total(){return total.get();}
    void addGB(){if(left.get()>=0)left.addAndGet(1_000_000_000L);}
    @Override public void asked(Object place){recent.asked(place,now());}
    @Override public void heard(Object place){recent.heard(place);}
    @Override public void answered(long nanos){recent.answered(nanos,now());}
    @Override public void bytes(String ip,long sent,long received){
        recent.bytes(sent,received,now());
        total.addAndGet(sent+received);
        gate.bytes(ip,sent,received);
    }
    @Override public boolean local(String ip){return gate.local(ip);}
    @Override public LocalProxy.State status(String ip,boolean register){return gate.status(ip,register);}
    @Override public boolean active(String ip){return gate.active(ip);}
    @Override public boolean full(String ip){return gate.full(ip);}
    @Override public boolean admit(String ip,boolean requireFull,boolean waitForWeb)throws InterruptedException{
        return !exhausted()&&gate.admit(ip,requireFull,waitForWeb)&&!exhausted();
    }
    @Override public boolean allowed(String ip){return !exhausted()&&gate.allowed(ip);}

    /** The last minute, from traffic that the relay carries anyway. All times are in milliseconds. */
    static final class Recent {
        static final int SECONDS=60, NONE=-1;
        private static final int USUAL=3, MOST=64; // One site that is slow or gone is not the whole internet.
        private static final long PATIENCE=5_000, OLD=30_000;
        private final long[] second=new long[SECONDS+4], down=new long[SECONDS+4], up=new long[SECONDS+4];
        private final long[] answeredAt=new long[32];
        private final int[] took=new int[32];
        private int answers;
        private final java.util.Set<Object> unanswered=new java.util.HashSet<>(); // places
        private long waiting, lastQuestion, received=-OLD;

        private int slot(long now){
            int i=(int)(now/1000%second.length);
            if(second[i]!=now/1000){second[i]=now/1000;down[i]=up[i]=0;}
            return i;
        }
        synchronized void bytes(long sent,long got,long now){
            int i=slot(now);
            up[i]+=sent;
            down[i]+=got;
            if(got>0){unanswered.clear();received=now;}
        }
        synchronized void asked(Object place,long now){
            if(unanswered.isEmpty()||now-lastQuestion>=OLD){unanswered.clear();waiting=now;}
            if(unanswered.size()<MOST)unanswered.add(place);
            lastQuestion=now;
        }
        /** Answers the question that opened a connection. Its data asks again. */
        synchronized void heard(Object place){unanswered.remove(place);}
        /** Something arrived a moment ago. */
        synchronized boolean alive(long now){return now-received<PATIENCE;}
        synchronized void answered(long nanos,long now){
            unanswered.clear();
            answeredAt[answers%took.length]=now;
            took[answers++%took.length]=(int)Math.min(Integer.MAX_VALUE,Math.max(1,nanos/1_000_000));
        }
        /** Received and sent bytes per second, oldest first, without the second that is still running. */
        synchronized long[][] flow(long now){
            long[][] all=new long[2][SECONDS];
            for(int n=0;n<SECONDS;n++){
                long s=now/1000-SECONDS+n;
                int i=(int)(s%second.length);
                if(s<0||second[i]!=s)continue;
                all[0][n]=down[i];
                all[1][n]=up[i];
            }
            return all;
        }
        /** The usual time of a first answer, zero if it is not known, NONE if the internet does not answer. */
        synchronized int reply(long now){
            if(unanswered.size()>=USUAL&&now-waiting>PATIENCE&&now-lastQuestion<OLD)return NONE;
            int[] some=new int[took.length];
            int n=0;
            for(int i=0;i<Math.min(answers,took.length);i++)if(now-answeredAt[i]<OLD)some[n++]=took[i];
            java.util.Arrays.sort(some,0,n);
            return n<USUAL?0:some[n/2];
        }
    }
}
