package ai.twolab.relay;

import android.app.*;
import ai.twolab.relay.LocalProxy.DialFailure;
import ai.twolab.relay.LocalProxy.Problem;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.*;
import android.net.wifi.*;
import android.os.*;
import java.io.*;
import java.net.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

public final class RelayService extends Service {
    static final String START="ai.twolab.relay.START", STOP="ai.twolab.relay.STOP";
    private static final String CHANNEL="private_link";
    // Only the main thread accesses the service and presentation state.
    static RelayService running;
    static String lastError="";
    String ssid="",pass="",address="",message="";
    RelaySettings options=RelaySettings.DEFAULT;
    String fingerprint="";
    boolean discoveryReady, recovered;
    private long readyAt, revision;
    private int boot = -1;
    private Discovery discovery;
    private SessionMeter meter;
    private final Runnable deadline=()->finish(tr("Session timer ended.","설정한 공유 시간이 끝났어요."));
    private String tr(String en,String ko){return options.korean?ko:en;}
    long totalBytes(){return meter==null?0:meter.total();}
    long remainingBytes(){return meter==null?-1:meter.remaining();}
    void addGB(){if(meter!=null)meter.addGB();}
    private WifiManager wifi;
    private ConnectivityManager cm;
    private WifiManager.LocalOnlyHotspotReservation reservation;
    private DirectGroup direct;
    // Only set by the framework callback for our own group. Never guess a Direct subnet.
    private volatile String groupInterface;
    private NetworkPolicy gate;
    private LocalProxy proxy;
    private int attempts;
    private final Handler ui=new Handler(Looper.getMainLooper());
    private final ExecutorService worker=Executors.newSingleThreadExecutor();
    private final AtomicBoolean stopped=new AtomicBoolean();
    private final Upstream.Connector connector=new Upstream.Connector(SystemClock::elapsedRealtime);
    private final Set<String> original=new HashSet<>();
    private Endpoint local;
    private long lastCheck;
    private PowerManager.WakeLock cpu;
    private static final long LEASE_MILLIS=15*60_000L;
    // User-started sharing only. The screen stays off. A timeout protects against failed cleanup.
    private final Runnable keepCpu=new Runnable(){
        @Override public void run(){
            if(stopped.get()||!options.keepAwake)return;
            try{
                if(cpu==null){
                    cpu=getSystemService(PowerManager.class).newWakeLock(
                            PowerManager.PARTIAL_WAKE_LOCK,"zRelay:sharing");
                    cpu.setReferenceCounted(false);
                }
                cpu.acquire(LEASE_MILLIS);
                ui.postDelayed(this,LEASE_MILLIS*2/3);
            }catch(RuntimeException ex){
                finish(tr("Android denied background sharing. Check battery settings or disable Keep sharing when locked.",
                        "백그라운드 공유를 시작할 수 없어요. 배터리 설정을 확인하거나 잠금 중 공유를 꺼 주세요."));
            }
        }
    };
    private void releaseCpu(){
        ui.removeCallbacks(keepCpu);
        if(cpu!=null){
            try{if(cpu.isHeld())cpu.release();}catch(RuntimeException ignored){}
            cpu=null;
        }
    }

    private final Runnable timeout=()->finish(tr("Wi-Fi timed out. Turn off the system hotspot and try again.","Wi-Fi가 열리지 않았어요. 모바일 핫스팟을 끄고 다시 시도하세요."));
    private final Runnable monitor=new Runnable(){
        public void run(){
            if(stopped.get()||gate==null)return;
            // Handler delays use uptime. Count deep sleep against the chosen wall duration too.
            if(SessionRecovery.timerEnded(options.stopMinutes,readyAt,SystemClock.elapsedRealtime())){
                deadline.run();return;
            }
            for(String ip:gate.expire())proxy.disconnect(ip);
            if(SystemClock.elapsedRealtime()-lastCheck>=4000){
                lastCheck=SystemClock.elapsedRealtime();
                worker.execute(()->{
                    try{
                        boolean ok=false;
                        for(Endpoint e:interfaces())if(e.key().equals(local.key()))ok=true;
                        if(!ok)ui.post(()->finish(tr("The Wi-Fi address changed. Sharing stopped.","전용 Wi-Fi 주소가 바뀌어 연결을 닫았어요.")));
                    }catch(Exception e){ui.post(()->finish(tr("Could not verify the Wi-Fi address. Sharing stopped.","Wi-Fi 주소를 다시 확인할 수 없어 중지했어요.")));}
                });
            }
            ui.postDelayed(this,1000);
        }
    };
    static final class Endpoint {
        String name;
        Inet4Address ip;
        int prefix;
        Endpoint(String name,Inet4Address ip,int prefix){this.name=name;this.ip=ip;this.prefix=prefix;}
        String key(){return name+" "+ip.getHostAddress()+"/"+prefix;}
    }
    private List<Endpoint> interfaces() throws SocketException{
        Set<String> upstream=new HashSet<>();
        for(Network n:cm.getAllNetworks()){
            LinkProperties lp=cm.getLinkProperties(n);
            NetworkCapabilities caps=cm.getNetworkCapabilities(n);
            if(lp!=null&&caps!=null&&(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                    ||caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)))upstream.add(lp.getInterfaceName());
        }
        List<Endpoint> out=new ArrayList<>();
        Enumeration<NetworkInterface> it=NetworkInterface.getNetworkInterfaces();
        while(it!=null&&it.hasMoreElements()){
            NetworkInterface ni=it.nextElement();String name=ni.getName();
            if(upstream.contains(name))continue;
            String group=groupInterface;
            if(group!=null ? !group.equals(name) :
                    !name.matches("(?i)(wlan|swlan|softap|ap|sap|wifi|bridge|br|virt_wifi|oemwifi)[A-Za-z0-9_.-]*"))continue;
            if(!ni.isUp()||ni.isLoopback())continue;
            for(InterfaceAddress link:ni.getInterfaceAddresses()){
                InetAddress ip=link.getAddress();int prefix=link.getNetworkPrefixLength();
                if(ip instanceof Inet4Address&&ip.isSiteLocalAddress()&&prefix>=16&&prefix<=30)
                    out.add(new Endpoint(name,(Inet4Address)ip,prefix));
            }
        }
        return out;
    }
    @Override public IBinder onBind(Intent i){return null;}
    private int restartMode(){
        return options.resumable() && boot>=0 ? START_STICKY : START_NOT_STICKY;
    }
    @Override public int onStartCommand(Intent i,int flags,int id){
        if(stopped.get())return START_NOT_STICKY;
        if(i!=null&&!START.equals(i.getAction())){finish("");return START_NOT_STICKY;}
        if(running==this)return restartMode();
        revision=RelaySettings.revision(this);
        options=RelaySettings.load(this);
        try{boot=android.provider.Settings.Global.getInt(getContentResolver(),
                android.provider.Settings.Global.BOOT_COUNT,-1);}
        catch(SecurityException unavailable){boot=-1;}
        // Only Android can deliver a null sticky restart. No alarm, worker or boot receiver
        // starts a session. Timed, metered, temporary and edited sessions always fail closed.
        recovered=i==null;
        if(recovered){
            if(!options.consumeSession(this,boot,SystemClock.elapsedRealtime())){
                finish("");return START_NOT_STICKY;
            }
        }else RelaySettings.clearSession(this);
        running=this;lastError="";
        message=recovered?tr("Restoring private Wi-Fi","전용 Wi-Fi 복구 중"):
                tr("Starting private Wi-Fi","전용 Wi-Fi 준비 중");
        wifi=getApplicationContext().getSystemService(WifiManager.class);cm=getSystemService(ConnectivityManager.class);
        try{
            getSystemService(NotificationManager.class).createNotificationChannel(
                    new NotificationChannel(CHANNEL,tr("Sharing status","Wi-Fi 공유 상태"),NotificationManager.IMPORTANCE_LOW));
            startForeground(11,notification(),ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE);
        }catch(RuntimeException e){finish(tr("Could not start sharing. Check app permissions.","공유 서비스를 시작할 수 없어요. 권한을 확인하세요."));return START_NOT_STICKY;}
        if(wifi==null||cm==null){finish(tr("No Wi-Fi service available on this phone.","이 기기에서는 Wi-Fi를 사용할 수 없어요."));return START_NOT_STICKY;}
        keepCpu.run();
        if(stopped.get())return START_NOT_STICKY;
        ui.postDelayed(timeout,35000);
        worker.execute(()->{
            final RelaySettings session;
            try{session=options.withStableWifi(this);}
            catch(Exception ex){
                ui.post(()->finish(tr("Unlock the phone and try again. If the saved password is unreadable, choose Settings → New password → Save.",
                        "잠금을 풀고 다시 시도하세요. 저장된 암호를 읽을 수 없으면 설정 → 새 암호 → 저장을 선택하세요.")));
                return;
            }
            try{
                if(session.randomWifi)for(Endpoint e:interfaces())original.add(e.key());
                ui.post(()->{
                    if(stopped.get())return;
                    if(recovered && revision!=RelaySettings.revision(this)){finish("");return;}
                    options=session;
                    requestWifi();
                });
            }catch(Exception ex){ui.post(()->finish(tr("Check the Nearby devices permission and try again.","Wi-Fi 주소 확인 권한이 없어요. 주변 기기 권한을 확인하세요.")));}
        });
        return restartMode();
    }
    private Notification notification(){
        int f=PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT;
        PendingIntent open=PendingIntent.getActivity(this,1,new Intent(this,MainActivity.class),f);
        PendingIntent stop=PendingIntent.getService(this,2,new Intent(this,RelayService.class).setAction(STOP),f);
        return new Notification.Builder(this,CHANNEL).setSmallIcon(R.drawable.status)
                .setContentTitle(tr("zRelay  ·  Private Wi-Fi","zRelay  ·  전용 Wi-Fi")).setContentText(message)
                .setContentIntent(open).setOngoing(true).setOnlyAlertOnce(true)
                .addAction(new Notification.Action.Builder(null,tr("Stop sharing","공유 종료"),stop).build()).build();
    }
    @SuppressWarnings("deprecation")
    private void requestWifi(){
        if(stopped.get())return;
        try{
            if(!options.randomWifi){
                direct=new DirectGroup(this,new DirectGroup.Listener(){
                    @Override public void ready(String name,String iface){
                        if(stopped.get())return;
                        groupInterface=iface;
                        ssid=name;
                        pass=options.passphrase;
                        message=tr("Checking Wi-Fi address","Wi-Fi 주소 확인 중");
                        locate();
                    }
                    @Override public void failed(String en,String ko){finish(tr(en,ko));}
                });
                direct.start(WifiProfile.directName(options.ssid),options.passphrase,recovered);
                return;
            }
            WifiManager.LocalOnlyHotspotCallback callback=new WifiManager.LocalOnlyHotspotCallback(){
                @Override public void onStarted(WifiManager.LocalOnlyHotspotReservation r){
                    if(stopped.get()){r.close();return;}
                    reservation=r;
                    SoftApConfiguration config=r.getSoftApConfiguration();
                    if(config==null||config.getSsid()==null||config.getPassphrase()==null||config.getPassphrase().length()<8){
                        finish(tr("Android could not start password-protected Wi-Fi.","보호된 Wi-Fi 정보를 받지 못해 중지했어요."));return;
                    }
                    ssid=config.getSsid();pass=config.getPassphrase();message=tr("Checking Wi-Fi address","Wi-Fi 주소 확인 중");
                    locate();
                }
                @Override public void onStopped(){finish(tr("Android ended this Wi-Fi session. Start again when ready.","Android에서 Wi-Fi를 종료했어요. 필요할 때 다시 열어 주세요."));}
                @Override public void onFailed(int code){
                    if(code==ERROR_INCOMPATIBLE_MODE)finish(tr("Turn off the system hotspot or Wi-Fi sharing, then retry.","기본 모바일 핫스팟이나 Wi-Fi 공유가 켜져 있어요. 설정에서 끄고 다시 시도하세요."));
                    else if(code==ERROR_NO_CHANNEL)finish(tr("No Wi-Fi channel available. Disconnect Wi-Fi and retry.","사용 가능한 Wi-Fi 채널이 없어요. Wi-Fi 연결을 해제한 뒤 다시 시도하세요."));
                    else if(code==ERROR_TETHERING_DISALLOWED)finish(tr("This device restricts Wi-Fi sharing.","이 기기에서 Wi-Fi 공유가 제한되어 있어요."));
                    else finish(tr("Wi-Fi failed ("+code+"). Check app permissions and turn off the system hotspot.","Wi-Fi 생성 실패 ("+code+"). 기본 모바일 핫스팟과 기기 권한을 확인하세요."));
                }
            };
            wifi.startLocalOnlyHotspot(callback,ui);
        }catch(SecurityException ex){finish(tr("Grant Nearby devices permission. On Android 11 or 12, enable precise location and location services.","주변 기기 권한을 허용하세요. Android 11·12에서는 위치 서비스도 켜야 합니다."));}
        catch(RuntimeException ex){finish(tr("Stop other hotspots or reset your custom Wi-Fi settings, then retry.","다른 핫스팟을 닫고 다시 시도하세요."));}
    }
    private void locate(){
        if(stopped.get())return;
        worker.execute(()->{
            LocalProxy listener=null;
            try{
                List<Endpoint> fresh=interfaces();fresh.removeIf(e->original.contains(e.key()));
                if(fresh.size()!=1){
                    ui.post(()->{
                        if(stopped.get())return;
                        if(++attempts>=18)finish(tr("Cannot identify the private IP. Disconnect from other networks, leave Wi-Fi on and retry.","전용 Wi-Fi의 주소를 특정할 수 없어요. Wi-Fi는 켜 두고 다른 네트워크 연결을 해제한 뒤 다시 시도하세요."));
                        else ui.postDelayed(this::locate,550);
                    });
                    return;
                }
                Endpoint ep=fresh.get(0);
                NetworkPolicy policy=new NetworkPolicy(ep.ip,ep.prefix,SystemClock::elapsedRealtime,options.idleMinutes);
                SessionMeter budget=new SessionMeter(policy,options.budgetMB);
                listener=new LocalProxy(ep.ip,options.port,budget,this::dial,options.http,options.https,options.korean,options.maxSessions,
                        options.splice && budget.unmetered() ? KernelRelay.available() : null);
                final LocalProxy server=listener;
                ui.post(()->{
                    if(stopped.get()){policy.close();server.close();return;}
                    ui.removeCallbacks(timeout);
                    gate=policy;proxy=server;local=ep;address=ep.ip.getHostAddress();meter=budget;
                    readyAt=SystemClock.elapsedRealtime();
                    if(restartMode()==START_STICKY)RelaySettings.markReady(this,revision,boot,readyAt);
                    if(options.stopMinutes>0)ui.postDelayed(deadline,options.stopMinutes*60_000L);
                    if(options.discovery)worker.execute(()->startDiscovery(ep,policy));
                    message=recovered?tr("Wi-Fi restored. Approve each laptop again.","Wi-Fi를 복구했어요. 각 노트북을 다시 승인하세요."):
                            tr("Manage device approvals","기기 승인 대기 및 연결 관리");
                    try{getSystemService(NotificationManager.class).notify(11,notification());}
                    catch(SecurityException ignored){ /* The foreground service can run with notifications muted. */ }
                    ui.post(monitor);
                });
            }catch(Exception ex){
                if(listener!=null)listener.close();
                ui.post(()->finish(tr("Could not listen on this port. Choose another proxy port in Settings.","프록시 수신을 시작하지 못했어요. 다른 공유 앱을 종료하고 다시 시도하세요.")));
            }
        });
    }
    private void startDiscovery(Endpoint ep,NetworkPolicy policy){
        try{
            Discovery live=new Discovery(ep.ip,ep.prefix,policy,options);
            ui.post(()->{
                if(stopped.get()){live.close();return;}
                discovery=live;fingerprint=live.code;
                proxy.setDiscoveryResponder(live::respond);
                discoveryReady=true;
            });
        }catch(Exception ignored){ /* The explicit proxy and PAC still work. */ }
    }
    String routeLabel(){
        Network n=cm.getActiveNetwork();
        NetworkCapabilities cap=n==null?null:cm.getNetworkCapabilities(n);
        if(cap==null || !cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET))
            return tr("Check the phone’s internet connection.","휴대전화 인터넷 연결을 확인하세요.");
        String type=cap.hasTransport(NetworkCapabilities.TRANSPORT_VPN)?"VPN":
                cap.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)?"Wi-Fi":
                cap.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)?tr("Mobile data","모바일 데이터"):
                tr("Other network","기타 네트워크");
        return tr("Phone route · ","휴대전화 연결망 · ")+type+
                (cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)?"":tr(" · Unverified"," · 연결 미확인"));
    }
    String kernelSummary(){
        LocalProxy current=proxy;
        if(current==null||!options.splice)return tr("Standard relay","일반 중계");
        if(options.budgetMB>0)return tr("Standard relay · data limit enabled","일반 중계 · 데이터 한도 적용 중");
        if(!current.kernelEnabled())return tr("Standard relay · splice unavailable","일반 중계 · splice 미지원");
        long n=current.kernelBytes(),retries=current.fallbacks();
        String label=tr("Kernel relay","커널 중계")+"  ·  "+MainActivity.size(n);
        return retries==0?label:label+tr("  ·  Fallbacks ","  ·  일반 중계 전환 ")+retries;
    }
    String diagnostics(String ip){return proxy==null?"":proxy.diagnostics(ip);}
    private Socket dial(String host,int port) throws IOException{
        if(stopped.get()||(port!=80&&port!=443)||host.length()>253||host.indexOf('%')>=0)throw new IOException("blocked");
        Network n=cm.getActiveNetwork();
        if(n==null)throw new DialFailure(Problem.OFFLINE);
        long limit=SystemClock.elapsedRealtime()+10000;
        try{return connect(n,host,port,limit);}
        catch(IOException ex){
            // A Wi-Fi/cellular handover can invalidate the original DNS or socket binding.
            // Retry only on a new default network, before forwarding any user bytes.
            Network next=cm.getActiveNetwork();
            if(stopped.get()||next==null||next.equals(n)||SystemClock.elapsedRealtime()>=limit)throw ex;
            return connect(next,host,port,limit);
        }
    }
    private Socket connect(Network n,String host,int port,long limit)throws IOException{
        NetworkCapabilities cap=cm.getNetworkCapabilities(n);
        if(cap==null||!cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET))
            throw new DialFailure(Problem.OFFLINE);
        InetAddress[] resolved;
        try { resolved=n.getAllByName(host); }
        catch (UnknownHostException ex) { throw new DialFailure(Problem.DNS); }
        if(resolved.length==0)throw new DialFailure(Problem.DNS);
        LinkProperties link=cm.getLinkProperties(n);
        IpPrefix prefix=link==null?null:link.getNat64Prefix();
        InetAddress[] ips=Upstream.candidates(resolved,
                prefix==null?null:prefix.getAddress().getAddress(),prefix==null?0:prefix.getPrefixLength());
        if(ips.length==0)throw new DialFailure(Problem.ADDRESS);
        Socket socket=connector.connect(ips,port,limit,n.getSocketFactory()::createSocket);
        if(socket!=null)return socket;
        throw new DialFailure(Problem.CONNECT);
    }
    List<NetworkPolicy.Client> clients(){return gate==null?Collections.emptyList():gate.snapshot();}
    boolean authorize(String ip,boolean approve){
        if(gate==null||!gate.set(ip,approve))return false;
        if(!approve)proxy.disconnect(ip);
        return true;
    }
    void finish(String reason){
        if(!stopped.compareAndSet(false,true))return;
        // Withdraw the sticky start immediately, before waiting on any socket or radio cleanup.
        stopSelf();
        releaseCpu();
        RelaySettings.clearSession(this);
        lastError=reason;
        if(running==this)running=null;
        ui.removeCallbacks(timeout);ui.removeCallbacks(monitor);ui.removeCallbacks(deadline);
        if(discovery!=null)discovery.close();
        if(gate!=null)gate.close();
        connector.close();
        if(proxy!=null)proxy.close();
        if(direct!=null)direct.close();
        if(reservation!=null)try{reservation.close();}catch(RuntimeException ignored){}
        worker.shutdownNow();
        stopForeground(STOP_FOREGROUND_REMOVE);
    }
    @Override public void onDestroy(){finish("");super.onDestroy();}
    // Removing the activity from Recents does not end a user-started foreground session.
    // Stop remains available through the app and the persistent notification.
}
