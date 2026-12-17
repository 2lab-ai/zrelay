package ai.twolab.relay;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.util.*;

/** No Android dependencies. All grants and byte counters belong to one AP reservation. */
final class NetworkPolicy implements LocalProxy.Gate {
    static final long IDLE = 15 * 60_000L;
    interface Clock { long now(); }
    static final int PENDING=0, ALLOWED=1, DENIED=2;
    static final class Client {
        final String ip;
        int state;
        long tx, rx, touched;
        Client(String ip,long when){this.ip=ip;touched=when;}
        Client copy(){
            Client c=new Client(ip,touched);
            c.state=state;c.tx=tx;c.rx=rx;
            return c;
        }
    }
    private final Clock clock;
    private final int host,mask;
    private boolean closed;
    private final LinkedHashMap<String,Client> clients=new LinkedHashMap<>();
    NetworkPolicy(Inet4Address ap,int prefix,Clock clock){
        if(!ap.isSiteLocalAddress()||prefix<16||prefix>30) throw new IllegalArgumentException("invalid AP");
        this.clock=clock; host=ipv4(ap.getHostAddress()); mask=-1<<(32-prefix);
    }
    private static int ipv4(String ip){
        if(ip==null||ip.length()>15) return -1;
        int out=0,octet=0,n=0,digits=0;
        for(int i=0;i<=ip.length();i++){
            char c=(i==ip.length())?'.':ip.charAt(i);
            if(c=='.'){
                if(digits==0||++n>4) return -1;
                out=(out<<8)|octet; octet=digits=0;
            }else{
                if(c<'0'||c>'9'||digits>=3||(octet==0&&digits>0))return -1;
                octet=octet*10+c-'0';digits++;
                if(octet>255)return -1;
            }
        }
        return n==4?out:-1;
    }
    boolean local(String ip){
        int a=ipv4(ip);
        return a!=-1 && a!=host && (a&mask)==(host&mask) && (a&~mask)!=0 && (a&~mask)!=~mask;
    }
    static boolean publicIP(InetAddress ip){
        if(ip.isAnyLocalAddress()||ip.isLoopbackAddress()||ip.isLinkLocalAddress()
                ||ip.isSiteLocalAddress()||ip.isMulticastAddress())return false;
        byte[] b=ip.getAddress();
        int x=b[0]&255,y=b[1]&255,z=b[2]&255,w=b[3]&255;
        if(b.length==4){
            return x>0 && x<224 && x!=127 && x!=10
                    && !(x==100 && y>=64 && y<128)
                    && !(x==169 && y==254) && !(x==172 && y>=16 && y<=31)
                    && !(x==192 && (y==168 || (y==0 && (z==0 || z==2)) || (y==88 && z==99)))
                    && !(x==198 && (y==18 || y==19 || (y==51 && z==100)))
                    && !(x==203 && y==0 && z==113);
        }
        // Native global IPv6, excluding special-purpose and documentation ranges.
        return b.length==16 && (x&224)==32 && !(x==32 && y==2)
                && !(x==32 && y==1 && (z<2 || (z==13 && w==184)))
                && !(x==63 && (y&240)==240);
    }
    @Override public synchronized boolean allowed(String ip){
        if(closed||!local(ip))return false;
        Client c=clients.get(ip);
        long now=clock.now();
        if(c==null){
            if(clients.size()<12)clients.put(ip,new Client(ip,now));
            return false;
        }
        if(c.state!=ALLOWED||now-c.touched>=IDLE)return false;
        c.touched=now;return true;
    }
    @Override public synchronized void bytes(String ip,long up,long down){
        Client c=clients.get(ip);
        if(!closed&&c!=null&&c.state==ALLOWED){
            c.tx+=up;c.rx+=down;c.touched=clock.now();
        }
    }
    synchronized boolean set(String ip,boolean allow){
        Client c=clients.get(ip);
        if(closed||c==null)return false;
        if(allow&&c.state!=ALLOWED){
            int count=0;for(Client other:clients.values())if(other.state==ALLOWED)count++;
            if(count>=2)return false;
        }
        c.state=allow?ALLOWED:DENIED;c.touched=clock.now();return true;
    }
    synchronized List<String> expire(){
        List<String> revoked=new ArrayList<>();
        long now=clock.now();
        Iterator<Client> it=clients.values().iterator();
        while(it.hasNext()){
            Client c=it.next();
            if(c.state==ALLOWED && now-c.touched>=IDLE){
                c.state=PENDING;c.touched=now;revoked.add(c.ip);
            }else if(c.state==PENDING&&now-c.touched>=180_000&&c.rx+c.tx==0)it.remove();
        }
        return revoked;
    }
    synchronized List<Client> snapshot(){
        List<Client> a=new ArrayList<>(); for(Client c:clients.values())a.add(c.copy());return a;
    }
    synchronized void close(){closed=true;clients.clear();}
}
