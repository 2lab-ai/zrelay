package ai.twolab.relay;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.util.*;

/** No Android dependencies. All grants and byte counters belong to one AP reservation. */
final class NetworkPolicy implements LocalProxy.Gate {
    interface Clock { long now(); }
    static final int PENDING=0, ALLOWED=1, DENIED=2;
    static final class Client {
        final String ip;
        int state;
        String mac; // Verified key digest, never an identifier supplied by the peer.
        boolean keyGrant;
        long tx, rx, touched;
        Client(String ip,long when){this.ip=ip;touched=when;}
        boolean needsApproval(){return state==PENDING||state==ALLOWED&&mac!=null&&!keyGrant;}
        Client copy(){
            Client c=new Client(ip,touched);
            c.mac=mac;c.keyGrant=keyGrant;c.state=state;c.tx=tx;c.rx=rx;
            return c;
        }
    }
    // Keep idle revocations until this reservation ends, even after a pending row is pruned.
    private final Set<String> expiredIps=new HashSet<>(), expiredKeys=new HashSet<>();
    private final Clock clock;
    private final int host,mask;
    private final long idle;
    private volatile boolean closed, checking;
    private final LinkedHashMap<String,Client> clients=new LinkedHashMap<>();
    NetworkPolicy(Inet4Address ap,int prefix,Clock clock){
        this(ap,prefix,clock,0);
    }
    NetworkPolicy(Inet4Address ap,int prefix,Clock clock,int idleMinutes){
        if(!ap.isSiteLocalAddress()||prefix<16||prefix>30) throw new IllegalArgumentException("invalid AP");
        if(clock==null||idleMinutes<0||idleMinutes>1440)
            throw new IllegalArgumentException("invalid access policy");
        this.idle=idleMinutes*60_000L;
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
    /** During a transient interface recheck, leave live tunnel accounting and idle expiry intact. */
    synchronized void setChecking(boolean value){
        if(!closed)checking=value;
    }
    @Override public boolean local(String ip){
        if(closed||checking)return false;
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
    /** Status, setup and PAC requests must never keep a grant alive. */
    @Override public synchronized LocalProxy.State status(String ip,boolean register){
        if(closed||!local(ip))return LocalProxy.State.BLOCKED;
        Client c=clients.get(ip);
        if(c==null){
            if(!register)return LocalProxy.State.EXPIRED;
            clients.put(ip,new Client(ip,clock.now()));
            return LocalProxy.State.PENDING;
        }
        if(c.state==DENIED)return LocalProxy.State.BLOCKED;
        if(c.state==ALLOWED&&(idle==0||clock.now()-c.touched<idle))return LocalProxy.State.APPROVED;
        if(c.state==PENDING&&register)c.touched=clock.now();
        return LocalProxy.State.PENDING;
    }
    // Transient radio checks pause new admissions only. Existing traffic still
    // observes revocation and idle expiry, without extending the grant on reads.
    @Override public synchronized boolean active(String ip){
        Client c=clients.get(ip);
        return !closed && c!=null && c.state==ALLOWED && (idle==0 || clock.now()-c.touched<idle);
    }
    @Override public synchronized boolean allowed(String ip){
        if(status(ip,true)!=LocalProxy.State.APPROVED)return false;
        if(idle>0)clients.get(ip).touched=clock.now();
        return true;
    }
    @Override public synchronized void bytes(String ip,long up,long down){
        Client c=clients.get(ip);
        if(!closed&&c!=null&&c.state==ALLOWED){
            c.tx+=up;c.rx+=down;
            if(idle>0)c.touched=clock.now();
        }
    }
    synchronized boolean set(String ip,boolean allow){
        Client c=clients.get(ip);
        if(closed||c==null||(allow&&checking))return false;
        c.keyGrant=allow&&c.mac!=null;
        c.state=allow?ALLOWED:DENIED;c.touched=clock.now();return true;
    }
    // A pending row may have been replaced since it was drawn.
    synchronized boolean approve(String ip,String displayedKey){
        Client c=clients.get(ip);
        return c!=null&&c.state!=DENIED&&displayedKey!=null&&Objects.equals(c.mac,displayedKey)&&set(ip,true);
    }
    synchronized boolean approvedKey(String ip,String digest){
        Client c=clients.get(ip);
        return active(ip)&&c.keyGrant&&digest.equals(c.mac);
    }
    synchronized boolean unblock(String ip){
        Client c=clients.get(ip);
        if(closed||checking||c==null||c.state!=DENIED)return false;
        expiredIps.add(ip);
        c.state=PENDING;
        c.mac=null;
        c.keyGrant=false;
        c.touched=clock.now();
        return true;
    }
    synchronized boolean identify(String ip,String key,boolean trusted){
        LocalProxy.State state=status(ip,false);
        if(state!=LocalProxy.State.PENDING&&state!=LocalProxy.State.APPROVED)return false;
        Client c=clients.get(ip);
        if(c.state==ALLOWED&&c.mac!=null&&!key.equals(c.mac))return false;
        c.mac=key;
        if(state==LocalProxy.State.APPROVED&&trusted&&!expiredIps.contains(ip)&&!expiredKeys.contains(key)){
            for(Client peer:clients.values())if(peer!=c&&key.equals(peer.mac)&&peer.state==ALLOWED)return true;
            c.keyGrant=true;
        }
        if(!trusted||c.state!=PENDING||expiredIps.contains(ip)||expiredKeys.contains(key))return true;
        // Never fan one remembered key out to multiple active addresses in this reservation.
        for(Client peer:clients.values())if(peer!=c&&key.equals(peer.mac)&&peer.state==ALLOWED)return true;
        return set(ip,true);
    }
    synchronized List<String> expire(){
        if(clients.isEmpty())return Collections.emptyList();
        List<String> revoked=Collections.emptyList();
        long now=clock.now();
        Iterator<Client> it=clients.values().iterator();
        while(it.hasNext()){
            Client c=it.next();
            if(c.state==ALLOWED && idle>0 && now-c.touched>=idle){
                expiredIps.add(c.ip);
                if(c.mac!=null)expiredKeys.add(c.mac);
                if(revoked.isEmpty())revoked=new ArrayList<>();
                c.state=PENDING;c.keyGrant=false;c.touched=now;revoked.add(c.ip);
            }else if(c.state==PENDING&&now-c.touched>=180_000&&c.rx+c.tx==0)it.remove();
        }
        return revoked;
    }
    synchronized List<Client> snapshot(){
        List<Client> a=new ArrayList<>(); for(Client c:clients.values())a.add(c.copy());return a;
    }
    synchronized void close(){closed=true;clients.clear();expiredIps.clear();expiredKeys.clear();}
}
