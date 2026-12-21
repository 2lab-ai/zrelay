package ai.twolab.relay;

import java.util.concurrent.atomic.AtomicLong;

/** Reserve before each write so concurrent clients cannot spend the same last bytes. */
final class SessionMeter implements LocalProxy.Gate {
    private final LocalProxy.Gate gate;
    private final AtomicLong total=new AtomicLong();
    private final AtomicLong left;
    SessionMeter(LocalProxy.Gate gate,int megabytes){
        this.gate=gate;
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
    @Override public void bytes(String ip,long sent,long received){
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
}
