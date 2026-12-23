package ai.twolab.relay;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.util.*;
import java.util.concurrent.TimeUnit;

/** No Android dependencies. All grants and byte counters belong to one AP reservation. */
final class NetworkPolicy implements LocalProxy.Gate {
    interface Clock { long now(); }
    static final int PENDING=0, ALLOWED=1, DENIED=2;
    enum Scope { NONE, WEB, FULL }
    static final class Client {
        final String ip;
        int state;
        String mac; // Verified key digest, never an identifier supplied by the peer.
        boolean keyGrant;
        boolean temporary;
        Scope scope=Scope.NONE;
        long tx, rx, touched, requestId;
        Client(String ip,long when){this.ip=ip;touched=when;}
        boolean needsApproval(){return state==PENDING||state==ALLOWED&&mac!=null&&!keyGrant;}
        Client copy(){
            Client c=new Client(ip,touched);
            c.mac=mac;c.keyGrant=keyGrant;c.temporary=temporary;c.scope=scope;c.state=state;c.tx=tx;c.rx=rx;c.requestId=requestId;
            return c;
        }
    }
    // Keep idle revocations until this reservation ends, even after a pending row is pruned.
    private final Set<String> expiredIps=new HashSet<>(), expiredKeys=new HashSet<>();
    private final Clock clock;
    private final int host,mask;
    private final long idle;
    private final int webWaitMillis;
    private long nextRequest;
    private int waiting;
    private volatile boolean closed, checking;
    // Called with the lock held after a request, grant or revocation. It must return at once.
    private Runnable changed=()->{};
    synchronized void onChange(Runnable listener){changed=listener;}
    private final LinkedHashMap<String,Client> clients=new LinkedHashMap<>();
    NetworkPolicy(Inet4Address ap,int prefix,Clock clock){
        this(ap,prefix,clock,0);
    }
    NetworkPolicy(Inet4Address ap,int prefix,Clock clock,int idleMinutes){
        this(ap,prefix,clock,idleMinutes,0);
    }
    NetworkPolicy(Inet4Address ap,int prefix,Clock clock,int idleMinutes,int webWaitMillis){
        if(!ap.isSiteLocalAddress()||prefix<16||prefix>30) throw new IllegalArgumentException("invalid AP");
        if(clock==null||idleMinutes<0||idleMinutes>1440||webWaitMillis<0||webWaitMillis>10_000)
            throw new IllegalArgumentException("invalid access policy");
        this.webWaitMillis=webWaitMillis;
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
        if(value)notifyAll();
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
            c=new Client(ip,clock.now());
            c.requestId=++nextRequest;
            clients.put(ip,c);
            changed.run();
            return LocalProxy.State.PENDING;
        }
        if(c.state==DENIED)return LocalProxy.State.BLOCKED;
        if(c.state==ALLOWED&&(idle==0||clock.now()-c.touched<idle))return LocalProxy.State.APPROVED;
        if(c.state==PENDING&&register)c.touched=clock.now();
        return LocalProxy.State.PENDING;
    }
    // Transient radio checks pause new admissions only. Existing traffic still
    // observes revocation and idle expiry, without extending the grant on reads.
    private boolean live(Client c){
        return !closed && c!=null && c.state==ALLOWED && (idle==0 || clock.now()-c.touched<idle);
    }
    @Override public synchronized boolean active(String ip){return live(clients.get(ip));}
    @Override public synchronized boolean full(String ip){
        Client c=clients.get(ip);
        return live(c)&&c.scope==Scope.FULL;
    }
    @Override public synchronized boolean allowed(String ip){return permit(ip,false);}
    private boolean permit(String ip,boolean requireFull){
        if(status(ip,true)!=LocalProxy.State.APPROVED||(requireFull&&clients.get(ip).scope!=Scope.FULL))return false;
        if(idle>0)clients.get(ip).touched=clock.now();
        return true;
    }
    // Keep half of LocalProxy's eight reserve workers free for controls. Only a
    // bodyless initial web request may wait, with no uplink socket or permit held.
    @Override public synchronized boolean admit(String ip,boolean requireFull,boolean waitForWeb)
            throws InterruptedException{
        if(permit(ip,requireFull))return true;
        Client c=clients.get(ip);
        if(!waitForWeb||requireFull||webWaitMillis==0||waiting>=4||c==null||c.state!=PENDING
                ||c.mac!=null||!local(ip))return false;
        long request=c.requestId;
        long deadline=System.nanoTime()+TimeUnit.MILLISECONDS.toNanos(webWaitMillis);
        waiting++;
        try{
            while(!closed&&!checking&&c.requestId==request&&c.state==PENDING){
                long left=deadline-System.nanoTime();
                if(left<=0)return false;
                TimeUnit.NANOSECONDS.timedWait(this,left);
            }
            return c.requestId==request&&c.scope==Scope.WEB&&clients.get(ip)==c&&permit(ip,false);
        }finally{waiting--;}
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
        if(closed||c==null||(allow&&(checking||c.state==DENIED)))return false;
        c.keyGrant=allow&&c.mac!=null;
        c.scope=allow?(c.mac==null?Scope.WEB:Scope.FULL):Scope.NONE;
        c.state=allow?ALLOWED:DENIED;c.touched=clock.now();
        if(!allow)c.requestId=++nextRequest;
        notifyAll();
        changed.run();
        return true;
    }
    // Reject stale buttons, including an expired request with a recycled IP.
    synchronized boolean matches(Client shown){
        Client c=clients.get(shown.ip);
        return !closed&&c!=null&&c.requestId==shown.requestId&&c.state==shown.state
                &&c.scope==shown.scope&&c.temporary==shown.temporary&&Objects.equals(c.mac,shown.mac);
    }
    synchronized boolean approveManual(Client shown){
        if(!matches(shown)||shown.mac!=null||shown.state!=PENDING||!set(shown.ip,true))return false;
        clients.get(shown.ip).scope=Scope.FULL;
        return true;
    }
    synchronized boolean approve(String ip,String displayedKey){
        Client c=clients.get(ip);
        // A matching pair of null keys grants exactly WEB. A stale guest
        // control cannot approve a key that arrived after the row was drawn.
        return c!=null&&c.needsApproval()&&Objects.equals(c.mac,displayedKey)&&set(ip,true);
    }
    synchronized boolean approvedKey(String ip,String digest){
        return approvedKey(ip,digest,false);
    }
    synchronized boolean approvedKey(String ip,String digest,boolean temporary){
        Client c=clients.get(ip);
        return full(ip)&&c.keyGrant&&c.temporary==temporary&&digest.equals(c.mac);
    }
    synchronized boolean unblock(String ip){
        Client c=clients.get(ip);
        if(closed||checking||c==null||c.state!=DENIED)return false;
        expiredIps.add(ip);
        c.state=PENDING;
        c.requestId=++nextRequest;
        c.mac=null;
        c.temporary=false;
        c.keyGrant=false;
        c.scope=Scope.NONE;
        c.touched=clock.now();
        notifyAll();
        changed.run();
        return true;
    }
    synchronized boolean identify(String ip,String key,boolean trusted){
        return identify(ip,key,trusted,false);
    }
    synchronized boolean identify(String ip,String key,boolean trusted,boolean temporary){
        LocalProxy.State state=status(ip,false);
        if(state!=LocalProxy.State.PENDING&&state!=LocalProxy.State.APPROVED)return false;
        Client c=clients.get(ip);
        // A new pending key may replace an old one. A signed key cannot change
        // its role mid-request, or inherit an approved key's session.
        if(key.equals(c.mac)&&temporary!=c.temporary)return false;
        if(c.state==ALLOWED&&c.mac!=null&&!key.equals(c.mac))return false;
        if(c.state==ALLOWED&&c.scope==Scope.FULL&&c.mac==null)return false;
        if(!key.equals(c.mac)){
            c.mac=key;
            c.temporary=temporary;
            c.requestId=++nextRequest;
            notifyAll();
            changed.run();
        }
        if(temporary)return true;
        if(state==LocalProxy.State.APPROVED&&trusted&&!expiredIps.contains(ip)&&!expiredKeys.contains(key)){
            for(Client peer:clients.values())if(peer!=c&&key.equals(peer.mac)&&peer.state==ALLOWED)return true;
            c.keyGrant=true;
            c.scope=Scope.FULL;
            changed.run();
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
                c.state=PENDING;c.keyGrant=false;c.scope=Scope.NONE;c.requestId=++nextRequest;
                c.touched=now;revoked.add(c.ip);notifyAll();changed.run();
            }else if(c.state==PENDING&&now-c.touched>=180_000&&c.rx+c.tx==0){it.remove();changed.run();}
        }
        return revoked;
    }
    synchronized List<Client> snapshot(){
        List<Client> a=new ArrayList<>(); for(Client c:clients.values())a.add(c.copy());return a;
    }
    synchronized void close(){closed=true;clients.clear();expiredIps.clear();expiredKeys.clear();notifyAll();}
}
