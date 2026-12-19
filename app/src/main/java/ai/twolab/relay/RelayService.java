package ai.twolab.relay;

import android.app.*;
import ai.twolab.relay.LocalProxy.DialFailure;
import ai.twolab.relay.LocalProxy.Problem;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.res.AssetFileDescriptor;
import android.content.res.AssetManager;
import android.net.wifi.p2p.WifiP2pManager;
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
    private MacTrust macTrust;
    private SessionMeter meter;
    private final Runnable deadline=()->{
        event("Stop timer elapsed.","공유 자동 종료 시간이 지났어요.");
        finish(tr("Session timer ended.","설정한 공유 시간이 끝났어요."));
    };
    private String tr(String en,String ko){return options.korean?ko:en;}
    long totalBytes(){return carriedBytes+(meter==null?0:meter.total());}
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
    // Publish the fully initialized catalog to the UI for offline checksum verification.
    private volatile ConnectDownloads downloads;
    ConnectDownloads catalog(){return downloads==null?ConnectDownloads.NONE:downloads;}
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

    private final LinkGuard health = new LinkGuard();
    private final LinkGuard.DefaultRoute<Network> route =
            new LinkGuard.DefaultRoute<>(SystemClock::elapsedRealtime, this::activeInternet);
    private boolean watchingRoute;
    // Run on the main handler. These are hints for waiting workers, never a
    // reason to recreate the private network or reissue an access grant.
    private final ConnectivityManager.NetworkCallback changesToRoute=new ConnectivityManager.NetworkCallback(){
        private Network awaitingCapabilities;
        @Override public void onAvailable(Network network){
            awaitingCapabilities=network;
            routeEvent(route.available(network));
        }
        @Override public void onLost(Network network){
            if(network.equals(awaitingCapabilities))awaitingCapabilities=null;
            routeEvent(route.lost(network));
        }
        @Override public void onBlockedStatusChanged(Network network,boolean blocked){
            LinkGuard.DefaultRoute.Event change=route.blocked(network,blocked);
            routeEvent(change);
            if(change==LinkGuard.DefaultRoute.Event.UNBLOCKED)refreshDatagrams();
        }
        @Override public void onCapabilitiesChanged(Network network,NetworkCapabilities capabilities){
            if(!capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET))return;
            route.signal();
            // Recheck once after a new default has Internet capability, not
            // on every signal-strength update while sharing.
            if(network.equals(awaitingCapabilities)){
                awaitingCapabilities=null;
                refreshDatagrams();
            }
        }
    };
    private void refreshDatagrams(){
        if(!stopped.get()&&proxy!=null&&options.extended)worker.execute(proxy::refreshDatagrams);
    }
    private void routeEvent(LinkGuard.DefaultRoute.Event change){
        switch(change){
            case LOST: event("Phone lost its default network.","휴대폰의 기본 네트워크가 끊겼어요."); break;
            case CHANGED: event("Phone switched networks.","휴대폰의 기본 네트워크가 바뀌었어요."); break;
            case BLOCKED: event("Android blocked network access for zRelay.","Android가 zRelay의 네트워크 접근을 차단했어요."); break;
            case AVAILABLE: event("Phone has a default network again.","휴대폰의 기본 네트워크가 다시 연결됐어요."); break;
            case UNBLOCKED: event("Android lifted the network restriction on zRelay.","Android가 zRelay의 네트워크 차단을 해제했어요."); break;
            default: break;
        }
    }
    private boolean inFlight, repairing;
    private long lastGroupCheck;
    private boolean registered, refreshGroup, groupUnavailable;
    // Broadcasts are hints only. Ignore extras and verify against the active channel.
    private final BroadcastReceiver changes=new BroadcastReceiver(){
        @Override public void onReceive(Context context,Intent intent){
            if(stopped.get())return;
            String action=intent.getAction();
            if(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED.equals(action)){
                event("Device idle mode changed.","기기 유휴 모드가 변경됐어요.");
            }else if(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED.equals(action)){
                event("Battery Saver setting changed.","절전 모드 설정이 변경됐어요.");
            }else if(Intent.ACTION_SCREEN_ON.equals(action)){
                refreshDatagrams();
            }
            route.signal();
            if(gate==null)return;
            if(WifiP2pManager.WIFI_P2P_CONNECTION_CHANGED_ACTION.equals(action)&&direct==null)return;
            refreshGroup=true;
            scheduleMonitor(true);
        }
    };
    private void watchChanges(){
        try{
            cm.registerDefaultNetworkCallback(changesToRoute,ui);
            watchingRoute=true;
        }catch(RuntimeException unavailable){ /* Workers still read the default on demand. */ }
        IntentFilter f=new IntentFilter(WifiP2pManager.WIFI_P2P_CONNECTION_CHANGED_ACTION);
        f.addAction(Intent.ACTION_SCREEN_ON);
        f.addAction(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED);
        f.addAction(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED);
        try{
            if(Build.VERSION.SDK_INT>=33)registerReceiver(changes,f,Context.RECEIVER_NOT_EXPORTED);
            else registerReceiver(changes,f);
            registered=true;
        }catch(RuntimeException unavailable){ /* Regular checks remain enabled. */ }
    }
    private long carriedBytes, carriedKernel, carriedFallback;
    int generation(){return health.generation();}
    boolean checking(){return health.checking();}
    private void event(String en,String ko){SharingHistory.record(this,en,ko);}
    private void notifyStatus(){
        try{getSystemService(NotificationManager.class).notify(11,notification());}
        catch(RuntimeException ignored){}
    }

    private final Runnable timeout=()->{
        if(repairing)retry();
        else finish(tr("Wi-Fi timed out. Turn off the system hotspot and try again.","Wi-Fi가 열리지 않았어요. 모바일 핫스팟을 끄고 다시 시도하세요."));
    };
    private final Runnable monitor=new Runnable(){
        public void run(){
            if(stopped.get()||gate==null)return;
            long now=SystemClock.elapsedRealtime();
            if(SessionRecovery.timerEnded(options.stopMinutes,readyAt,now)){deadline.run();return;}
            List<String> expired=gate.expire();
            for(String ip:expired)proxy.disconnect(ip);
            if(!expired.isEmpty())event("Idle approvals expired. Wi-Fi is still on.","미사용 기기 승인이 만료됐어요. Wi-Fi는 계속 켜져 있어요.");
            if(!inFlight && now-lastCheck>=health.checkInterval(refreshGroup)){
                lastCheck=now;
                checkLink();
            }
            scheduleMonitor(false);
        }
    };
    private void scheduleMonitor(boolean expedite){
        if(stopped.get()||gate==null)return;
        boolean timed=options.idleMinutes>0||options.stopMinutes>0;
        if(expedite){
            // Never push back an existing expiry sweep on repeated broadcasts.
            if(timed)return;
            ui.removeCallbacks(monitor);
        }
        long elapsed=SystemClock.elapsedRealtime()-lastCheck;
        ui.postDelayed(monitor,health.monitorDelay(refreshGroup,elapsed,inFlight,timed));
    }
    private void checkLink(){
        int token=generation();
        Endpoint expected=local;
        boolean verifyGroup=refreshGroup;
        refreshGroup=false;
        inFlight=true;
        worker.execute(()->{
            LinkGuard.State seen;
            try{
                int state=options.randomWifi?WifiManager.WIFI_STATE_ENABLED:wifi.getWifiState();
                if(state==WifiManager.WIFI_STATE_DISABLED||state==WifiManager.WIFI_STATE_DISABLING)
                    seen=LinkGuard.State.WIFI_OFF;
                else if(state!=WifiManager.WIFI_STATE_ENABLED)seen=LinkGuard.State.QUERY_FAILED;
                else {
                    seen=LinkGuard.State.ADDRESS_MISSING;
                    for(Endpoint e:interfaces(expected)){
                        if(e.key().equals(expected.key())){seen=LinkGuard.State.HEALTHY;break;}
                        if(e.name.equals(expected.name)||e.ip.equals(expected.ip))seen=LinkGuard.State.OTHER_NETWORK;
                    }
                }
            }catch(UpstreamConflict conflict){seen=LinkGuard.State.OTHER_NETWORK;}
            catch(SecurityException denied){seen=LinkGuard.State.PERMISSION_LOST;}
            catch(Exception transientFailure){seen=LinkGuard.State.QUERY_FAILED;}
            LinkGuard.State snapshot=seen;
            ui.post(()->{
                if(!health.current(token)||gate==null)return;
                long now=SystemClock.elapsedRealtime();
                if(direct!=null && (snapshot==LinkGuard.State.ADDRESS_MISSING ||
                        snapshot==LinkGuard.State.HEALTHY && (verifyGroup||health.checking()||now-lastGroupCheck>=20000L))){
                    if(snapshot==LinkGuard.State.ADDRESS_MISSING)gate.setChecking(true);
                    lastGroupCheck=now;
                    direct.check(group->{
                        if(!health.current(token)||gate==null)return;
                        if(snapshot==LinkGuard.State.HEALTHY && group==LinkGuard.State.GROUP_MISSING){
                            if(!groupUnavailable)event("Group report unavailable. Original Wi-Fi interface still active.",
                                    "그룹 정보가 보이지 않지만 기존 Wi-Fi는 유지 중이에요.");
                            groupUnavailable=true;
                        }else if(group==LinkGuard.State.HEALTHY)groupUnavailable=false;
                        observed(LinkGuard.combine(snapshot,group));
                    });
                }else observed(snapshot);
            });
        });
    }
    private void observed(LinkGuard.State state){
        inFlight=false;
        if(stopped.get()||gate==null)return;
        if(state==LinkGuard.State.HEALTHY&&!proxy.isListening())state=LinkGuard.State.LISTENER_CLOSED;
        boolean pending=health.checking();
        switch(health.observe(state)){
            case KEEP:
                if(pending){
                    gate.setChecking(false);
                    event("Wi-Fi verified again. Connections retained.","Wi-Fi를 다시 확인했어요. 기존 연결을 유지했어요.");
                }
                return;
            case CHECK:
                gate.setChecking(true);
                if(!pending)logFault(state);
                scheduleMonitor(true);
                return;
            case RESTORE:
                logFault(state);
                retry();
                return;
            case STOP:
                logFault(state);
                if(state==LinkGuard.State.WIFI_OFF)
                    finish(tr("Wi-Fi is off. Turn it on to share again.","Wi-Fi가 꺼져 있어요. 다시 공유하려면 Wi-Fi를 켜세요."));
                else if(state==LinkGuard.State.PERMISSION_LOST)
                    finish(tr("Check Wi-Fi permissions and start again.","Wi-Fi 권한을 확인하고 다시 시작하세요."));
                else finish(tr("The private network changed. Start sharing again.","전용 네트워크가 바뀌었어요. 공유를 다시 시작하세요."));
        }
    }
    private void logFault(LinkGuard.State state){
        switch(state){
            case CHANNEL_LOST: event("Wi-Fi Direct control channel lost.","Wi-Fi Direct 제어 채널이 끊겼어요."); break;
            case GROUP_MISSING: event("Android did not report the Wi-Fi Direct group.","Android가 Wi-Fi Direct 그룹을 찾지 못했어요."); break;
            case LISTENER_CLOSED: event("Proxy listener closed unexpectedly.","프록시 수신이 예기치 않게 중단됐어요."); break;
            case OTHER_NETWORK: event("Network identity changed.","네트워크 정보가 달라졌어요."); break;
            case PERMISSION_LOST: event("Android denied Wi-Fi access.","Android가 Wi-Fi 접근을 거부했어요."); break;
            case WIFI_OFF: event("Phone Wi-Fi switched off.","휴대폰 Wi-Fi가 꺼졌어요."); break;
            case ADDRESS_MISSING: event("Private address missing.","전용 Wi-Fi 주소가 보이지 않아요."); break;
            default: event("Wi-Fi lookup failed.","Wi-Fi 상태 조회에 실패했어요.");
        }
    }
    private boolean mayRestore(){
        if(stopped.get()||!options.resumable()||revision!=RelaySettings.revision(this))return false;
        try{return wifi!=null&&wifi.isWifiEnabled();}
        catch(RuntimeException e){return false;}
    }
    private void retry(){
        if(stopped.get())return;
        // A user-selected timer or quota must never be reset by an automatic restart.
        long wait=health.beginRetry(SystemClock.elapsedRealtime(),mayRestore());
        if(wait<0){
            event("Automatic recovery unavailable or retries exhausted.","자동 복구 조건이 맞지 않거나 재시도 횟수를 초과했어요.");
            finish(tr("Wi-Fi interrupted. See Settings → Screen lock → Connection history.",
                    "Wi-Fi가 중단됐어요. 설정 → 화면 잠금 → 연결 기록을 확인하세요."));
            return;
        }
        repairing=recovered=true;
        int token=generation();
        ui.removeCallbacks(timeout);
        ui.removeCallbacks(monitor);
        RelaySettings.clearSession(this);
        if(meter!=null)carriedBytes+=meter.total();
        if(proxy!=null){carriedKernel+=proxy.kernelBytes();carriedFallback+=proxy.fallbacks();}
        closeEndpoints();
        address=ssid=pass=fingerprint="";
        discoveryReady=inFlight=groupUnavailable=false;
        local=null;
        attempts=0;
        message=tr("Restoring saved Wi-Fi","고정 Wi-Fi 복구 중")+"  ·  "+health.attempts()+"/3";
        event("Retrying saved Wi-Fi ("+health.attempts()+"/3).","고정 Wi-Fi를 복구하고 있어요 ("+health.attempts()+"/3).");
        notifyStatus();
        ui.postDelayed(()->{
            if(!health.current(token))return;
            if(!mayRestore()){
                finish(tr("Wi-Fi is off or settings changed. Start sharing again.","Wi-Fi가 꺼졌거나 설정이 변경됐어요. 다시 시작하세요."));return;
            }
            // Retain our handle until this point so Stop during backoff can clean up.
            // Detach without a global remove: the group may have changed ownership.
            if(direct!=null){direct.detach();direct=null;}
            groupInterface=null;
            ui.postDelayed(timeout,options.randomWifi?35000:65000);
            requestWifi();
        },wait);
    }

    private void closeEndpoints(){
        if(gate!=null){gate.close();gate=null;}
        macTrust=null;
        if(discovery!=null){discovery.close();discovery=null;}
        if(proxy!=null){proxy.close();proxy=null;}
        meter=null;
    }
    static final class Endpoint {
        final String name;
        final Inet4Address ip;
        final int prefix, index;
        Endpoint(String name,Inet4Address ip,int prefix,int index){
            this.name=name;this.ip=ip;this.prefix=prefix;this.index=index;
        }
        // Recreated groups can reuse the same interface name, address and subnet.
        // Never transfer active approvals to a different kernel interface.
        String key(){return name+"#"+index+" "+ip.getHostAddress()+"/"+prefix;}
    }
    private static final class UpstreamConflict extends SocketException {}
    private List<Endpoint> interfaces() throws SocketException{return interfaces(null);}
    private List<Endpoint> interfaces(Endpoint expected) throws SocketException{
        Set<String> upstream=new HashSet<>();
        for(Network n:cm.getAllNetworks()){
            LinkProperties lp=cm.getLinkProperties(n);
            NetworkCapabilities caps=cm.getNetworkCapabilities(n);
            if(lp!=null&&caps!=null&&(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                    ||caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)))upstream.add(lp.getInterfaceName());
        }
        if(expected!=null&&upstream.contains(expected.name))throw new UpstreamConflict();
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
                    out.add(new Endpoint(name,(Inet4Address)ip,prefix,ni.getIndex()));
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
        if(!options.noticeAccepted(this)){
            stopSelf();
            return START_NOT_STICKY;
        }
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
        if(recovered)event("Android restarted the service.","Android가 공유 서비스를 다시 시작했어요.");
        else event(options.randomWifi?"Temporary Wi-Fi requested.":"Saved Wi-Fi requested.",
                options.randomWifi?"임시 Wi-Fi 시작 요청":"고정 Wi-Fi 시작 요청");
        message=recovered?tr("Restoring private Wi-Fi","전용 Wi-Fi 복구 중"):
                tr("Starting private Wi-Fi","전용 Wi-Fi 준비 중");
        wifi=getApplicationContext().getSystemService(WifiManager.class);cm=getSystemService(ConnectivityManager.class);
        try{
            getSystemService(NotificationManager.class).createNotificationChannel(
                    new NotificationChannel(CHANNEL,tr("Sharing status","Wi-Fi 공유 상태"),NotificationManager.IMPORTANCE_LOW));
            startForeground(11,notification(),ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE);
        }catch(RuntimeException e){finish(tr("Could not start sharing. Check app permissions.","공유 서비스를 시작할 수 없어요. 권한을 확인하세요."));return START_NOT_STICKY;}
        if(wifi==null||cm==null){finish(tr("No Wi-Fi service available on this phone.","이 기기에서는 Wi-Fi를 사용할 수 없어요."));return START_NOT_STICKY;}
        watchChanges();
        keepCpu.run();
        if(stopped.get())return START_NOT_STICKY;
        ui.postDelayed(timeout,options.randomWifi?35000:65000);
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
                final int token=generation();
                direct=new DirectGroup(this,new DirectGroup.Listener(){
                    @Override public void ready(String name,String iface){
                        if(!health.current(token))return;
                        if(recovered&&!mayRestore()){finish(tr("Settings or Wi-Fi changed.","설정이나 Wi-Fi 상태가 바뀌었어요."));return;}
                        groupInterface=iface;
                        ssid=name;
                        pass=options.passphrase;
                        message=tr("Checking Wi-Fi address","Wi-Fi 주소 확인 중");
                        locate();
                    }
                    @Override public void failed(String en,String ko){
                        if(!health.current(token))return;
                        event(en,ko);
                        if(repairing)retry();else finish(tr(en,ko));
                    }
                    @Override public void channelLost(){
                        if(!health.current(token))return;
                        if(gate!=null)observed(LinkGuard.State.CHANNEL_LOST);
                        else if(repairing)retry();
                        else {
                            logFault(LinkGuard.State.CHANNEL_LOST);
                            finish(tr("Wi-Fi Direct disconnected. Try again.","Wi-Fi Direct 연결이 끊겼어요. 다시 시도하세요."));
                        }
                    }
                },worker);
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
                @Override public void onStopped(){
                    if(stopped.get())return;
                    event("Android stopped the temporary hotspot.","Android가 임시 핫스팟을 종료했어요.");
                    finish(tr("Android ended this Wi-Fi session. Start again when ready.","Android에서 Wi-Fi를 종료했어요. 필요할 때 다시 열어 주세요."));
                }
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
    private ConnectDownloads connectDownloads(){
        if(downloads!=null)return downloads;
        AssetManager assets=getAssets();
        downloads=new ConnectDownloads(new ConnectDownloads.Source(){
            @Override public long length(String asset)throws IOException{
                try(AssetFileDescriptor fd=assets.openFd(asset)){return fd.getLength();}
            }
            @Override public InputStream open(String asset)throws IOException{
                return assets.open(asset,AssetManager.ACCESS_STREAMING);
            }
        });
        return downloads;
    }
    private void locate(){
        final int token=generation();
        if(stopped.get())return;
        worker.execute(()->{
            LocalProxy listener=null;
            try{
                List<Endpoint> fresh=interfaces();fresh.removeIf(e->original.contains(e.key()));
                if(fresh.size()!=1){
                    ui.post(()->{
                        if(!health.current(token))return;
                        if(++attempts>=18 && repairing){retry();return;}
                        if(attempts>=18)finish(tr("Cannot identify the private IP. Disconnect from other networks, leave Wi-Fi on and retry.","전용 Wi-Fi의 주소를 특정할 수 없어요. Wi-Fi는 켜 두고 다른 네트워크 연결을 해제한 뒤 다시 시도하세요."));
                        else ui.postDelayed(()->{if(health.current(token))locate();},550);
                    });
                    return;
                }
                Endpoint ep=fresh.get(0);
                NetworkPolicy policy=new NetworkPolicy(ep.ip,ep.prefix,SystemClock::elapsedRealtime,options.idleMinutes);
                SessionMeter budget=new SessionMeter(policy,options.budgetMB);
                listener=new LocalProxy(ep.ip,options.port,budget,this::dial,options.http,options.https,options.korean,options.maxSessions,
                        options.splice && budget.unmetered() ? KernelRelay.available() : null,connectDownloads(),options.extended,datagrams,this::echo);
                if(options.discovery)listener.startWpad(80);
                final LocalProxy server=listener;
                ui.post(()->{
                    if(!health.current(token)){policy.close();server.close();return;}
                    if(recovered&&!mayRestore()){
                        policy.close();server.close();
                        finish(tr("Settings or Wi-Fi changed.","설정이나 Wi-Fi 상태가 바뀌었어요."));return;
                    }
                    ui.removeCallbacks(timeout);
                    gate=policy;proxy=server;local=ep;address=ep.ip.getHostAddress();meter=budget;
                    readyAt=SystemClock.elapsedRealtime();
                    lastGroupCheck=readyAt;
                    lastCheck=readyAt;
                    health.ready(readyAt);
                    repairing=false;
                    event(recovered?"Saved Wi-Fi restored. Fresh approvals required.":"Sharing ready.",
                            recovered?"고정 Wi-Fi 복구 완료. 다시 승인해 주세요.":"Wi-Fi 공유 준비 완료");
                    if(restartMode()==START_STICKY)RelaySettings.markReady(this,revision,boot,readyAt);
                    if(options.stopMinutes>0)ui.postDelayed(deadline,options.stopMinutes*60_000L);
                    if(options.discovery)worker.execute(()->startDiscovery(ep,policy));
                    message=recovered?tr("Wi-Fi restored. Check device approvals.","Wi-Fi를 복구했어요. 기기 승인을 확인하세요."):
                            tr("Manage device approvals","기기 승인 대기 및 연결 관리");
                    notifyStatus();
                    ui.post(monitor);
                });
            }catch(Exception ex){
                if(listener!=null)listener.close();
                ui.post(()->{
                    if(!health.current(token))return;
                    if(repairing)retry();
                    else finish(tr("Could not listen on this port. Choose another proxy port in Settings.","프록시 수신을 시작하지 못했어요. 다른 공유 앱을 종료하고 다시 시도하세요."));
                });
            }
        });
    }
    private void startDiscovery(Endpoint ep,NetworkPolicy policy){
        try{
            Discovery live=new Discovery(ep.ip,ep.prefix,policy,options);
            ui.post(()->{
                if(stopped.get()||gate!=policy){live.close();return;}
                discovery=live;fingerprint=live.code;
                if(options.allApps()){
                    macTrust=new MacTrust(live.session,policy,meter,new RememberedMacs(this),SystemClock::elapsedRealtime);
                    proxy.setMacResponder(macTrust);
                }
                proxy.setDiscoveryResponder(live::respond);
                discoveryReady=true;
            });
        }catch(Exception ignored){ /* The explicit proxy and PAC still work. */ }
    }
    boolean wpadListening(){return proxy!=null && proxy.wpadListening();}
    String routeLabel(){
        if(route.blocked())return tr("Android is blocking network access for zRelay.","Android가 zRelay의 네트워크 접근을 차단 중이에요.");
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
        long n=carriedKernel+current.kernelBytes(),retries=carriedFallback+current.fallbacks();
        String label=tr("Kernel relay","커널 중계")+"  ·  "+MainActivity.size(n);
        return retries==0?label:label+tr("  ·  Fallbacks ","  ·  일반 중계 전환 ")+retries;
    }
    String diagnostics(String ip){return proxy==null?"":proxy.diagnostics(ip);}
    private Network activeInternet(){
        Network n=cm.getActiveNetwork();
        NetworkCapabilities cap=n==null?null:cm.getNetworkCapabilities(n);
        return cap!=null&&cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)?n:null;
    }
    private <T> T onDefault(long deadline,LinkGuard.DefaultRoute.Open<Network,T> attempt)throws IOException{
        T result=route.open(deadline,attempt);
        if(result==null)throw new DialFailure(Problem.OFFLINE);
        return result;
    }
    private Socket dial(String host,int port) throws IOException{
        if(stopped.get()||port<1||port>65535
                ||(!options.extended && !(port==80&&options.http) && !(port==443&&options.https)))
            throw new IOException("blocked");
        long limit=SystemClock.elapsedRealtime()+10000;
        return onDefault(limit,n->connect(n,host,port,limit));
    }
    private Socket connect(Network n,String host,int port,long limit)throws IOException{
        InetAddress[] ips=resolve(n,host);
        Socket socket=connector.connect(ips,port,limit,n.getSocketFactory()::createSocket);
        if(socket!=null)return socket;
        throw new DialFailure(Problem.CONNECT);
    }
    private LocalProxy.Echo echo(String host)throws IOException{
        if(!options.extended)throw new DialFailure(Problem.ADDRESS);
        return onDefault(SystemClock.elapsedRealtime()+10000,n->{
            InetAddress address=resolve(n,host)[0];
            return ()->IcmpEcho.ping(n.getNetworkHandle(),address);
        });
    }
    private final LocalProxy.DatagramDialer datagrams=new LocalProxy.DatagramDialer(){
        @Override public LocalProxy.UdpEndpoint connect(String host,int port)throws IOException{
            if(!options.extended||port<1||port>65535)throw new DialFailure(Problem.ADDRESS);
            return onDefault(SystemClock.elapsedRealtime()+10000,n->bindDatagram(n,host,port));
        }
        @Override public long currentNetwork(){
            if(stopped.get()||route.blocked())return 0;
            try{
                Network active=activeInternet();
                return active==null?0:active.getNetworkHandle();
            }catch(RuntimeException unavailable){return 0;}
        }
    };
    private LocalProxy.UdpEndpoint bindDatagram(Network n,String host,int port)throws IOException{
        InetAddress address=resolve(n,host)[0];
        DatagramSocket socket=new DatagramSocket(null);
        try {
            n.bindSocket(socket);
            socket.bind(new InetSocketAddress(0));
            return new LocalProxy.UdpEndpoint(socket,new InetSocketAddress(address,port),n.getNetworkHandle());
        } catch (IOException|RuntimeException ex) {
            socket.close();
            throw ex;
        }
    }
    private InetAddress[] resolve(Network n,String host)throws IOException{
        if(stopped.get()||n==null)throw new DialFailure(Problem.OFFLINE);
        if(host.length()>253||host.indexOf('%')>=0)throw new DialFailure(Problem.ADDRESS);
        InetAddress[] resolved;
        try { resolved=n.getAllByName(host); }
        catch (UnknownHostException ex) { throw new DialFailure(Problem.DNS); }
        if(resolved.length==0)throw new DialFailure(Problem.DNS);
        LinkProperties link=cm.getLinkProperties(n);
        IpPrefix prefix=link==null?null:link.getNat64Prefix();
        InetAddress[] ips=Upstream.candidates(resolved,
                prefix==null?null:prefix.getAddress().getAddress(),prefix==null?0:prefix.getPrefixLength());
        if(ips.length==0)throw new DialFailure(Problem.ADDRESS);
        return ips;
    }
    List<NetworkPolicy.Client> clients(){return gate==null?Collections.emptyList():gate.snapshot();}
    boolean authorize(int token,String ip,boolean approve){
        if(!health.current(token)||gate==null)return false;
        if(!approve&&macTrust!=null){
            List<String> blocked=macTrust.block(ip);
            for(String peer:blocked)proxy.disconnect(peer);
            return !blocked.isEmpty();
        }
        if(!gate.set(ip,approve))return false;
        if(!approve)proxy.disconnect(ip);
        return true;
    }
    boolean remember(int token,String ip,String key){
        return health.current(token)&&macTrust!=null&&macTrust.remember(ip,key);
    }
    void forget(String key){
        if(macTrust==null)new RememberedMacs(this).update(key,false);
        else for(String peer:macTrust.forget(key))proxy.disconnect(peer);
    }
    void finish(String reason){
        if(!stopped.compareAndSet(false,true))return;
        route.close();
        if(watchingRoute){
            watchingRoute=false;
            try{cm.unregisterNetworkCallback(changesToRoute);}catch(RuntimeException ignored){}
        }
        health.stop();
        if(registered){
            registered=false;
            try{unregisterReceiver(changes);}catch(IllegalArgumentException ignored){}
        }
        if(reason.isEmpty()&&running==this)event("Sharing stopped.","공유를 종료했어요.");
        else if(!reason.isEmpty()&&running==this)event("Sharing ended. See the preceding event.","공유가 종료됐어요. 직전 기록을 확인하세요.");
        // Withdraw the sticky start immediately, before waiting on any socket or radio cleanup.
        stopSelf();
        releaseCpu();
        RelaySettings.clearSession(this);
        lastError=reason;
        if(running==this)running=null;
        ui.removeCallbacks(timeout);ui.removeCallbacks(monitor);ui.removeCallbacks(deadline);
        closeEndpoints();
        connector.close();
        if(direct!=null)direct.close();
        if(reservation!=null)try{reservation.close();}catch(RuntimeException ignored){}
        worker.shutdownNow();
        stopForeground(STOP_FOREGROUND_REMOVE);
    }
    @Override public void onDestroy(){finish("");super.onDestroy();}
    // Removing the activity from Recents does not end a user-started foreground session.
    // Stop remains available through the app and the persistent notification.
}
