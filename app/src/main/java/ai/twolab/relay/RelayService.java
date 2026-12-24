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
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;
import java.io.*;
import java.net.*;
import java.util.*;
import java.nio.channels.SocketChannel;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

public final class RelayService extends Service {
    static final String START="ai.twolab.relay.START", STOP="ai.twolab.relay.STOP";
    static final String REQUEST="ai.twolab.relay.REQUEST";
    private static final String CHANNEL="private_link", REQUESTS="approval_requests";
    private static final int STATUS_ID=11, REQUEST_ID=12;
    // Only the main thread accesses the service and presentation state.
    static RelayService running;
    // Why the last session ended or could not start. Null after an ordinary stop.
    static Trouble trouble;
    // A resumed screen that shows the request itself needs no notification.
    private static boolean deciding;
    static void decide(boolean here){
        deciding=here;
        // The next screen may show the request too, so leaving one does not alert at once.
        if(running!=null)running.ui.postDelayed(running.changed,here?0:1200);
    }
    String ssid="",pass="",address="",message="";
    RelaySettings options=RelaySettings.DEFAULT;
    String fingerprint="",fullFingerprint="";
    ApprovalCode approvalCode(){return macTrust==null?null:macTrust.codes;}
    boolean discoveryReady, discoveryFailed, recovered;
    private long readyAt, revision;
    private int boot = -1;
    private Discovery discovery;
    private MacTrust macTrust;
    private SessionMeter meter;
    private final Runnable deadline=()->{
        event("Stop timer elapsed.","공유 자동 종료 시간이 지났어요.");
        finish(Trouble.TIMER);
    };
    private boolean korean;
    private String tr(String en,String ko){return korean?ko:en;}
    long totalBytes(){return carriedBytes+(meter==null?0:meter.total());}
    long remainingBytes(){return meter==null?-1:meter.remaining();}
    void addGB(){if(meter!=null)meter.addGB();}
    /** Received and sent bytes in each second of the last minute. */
    long[][] flow(){return meter==null?new long[2][SessionMeter.Recent.SECONDS]:meter.recent.flow(meter.now());}
    /** Received and sent bytes per second, over the last three seconds. */
    long[] rate(){
        long[] rate=new long[2];
        long[][] flow=flow();
        for(int way=0;way<2;way++)for(int i=1;i<=3;i++)rate[way]+=flow[way][flow[way].length-i]/3;
        return rate;
    }
    int reply(){return meter==null?0:meter.recent.reply(meter.now());}
    /** Something arrived a moment ago, or Android itself reached the internet over this network. */
    boolean checked(){
        if(meter!=null&&meter.recent.alive(meter.now()))return true;
        Network n=cm.getActiveNetwork();
        NetworkCapabilities cap=n==null?null:cm.getNetworkCapabilities(n);
        return cap!=null&&cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED);
    }
    boolean exemptionAsked; // Reopening the Wi-Fi is no reason to ask again.
    /** Without the exemption Android may put a phone in a pocket to sleep while it shares. */
    boolean limited(){return options.keepAwake&&!RelayScreen.exempt(this);}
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
                finish(Trouble.BACKGROUND);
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

    private boolean dim;
    boolean dims(){return dim;}
    /** The language and the dimmed screen apply to the running session at once. */
    void apply(RelaySettings now){
        dim=now.dim;
        if(korean!=now.korean){
            korean=now.korean;
            channels();
            if(proxy!=null)proxy.speak(korean);
            announced=-1; // A waiting request is announced again in the chosen language.
        }
        devicesChanged();
    }
    // Android updates the names of channels that exist already.
    private void channels(){
        NotificationManager notes=getSystemService(NotificationManager.class);
        notes.createNotificationChannel(
                new NotificationChannel(CHANNEL,tr("Sharing status","공유 상태"),NotificationManager.IMPORTANCE_LOW));
        notes.createNotificationChannel(
                new NotificationChannel(REQUESTS,tr("Approval requests","승인 요청"),NotificationManager.IMPORTANCE_HIGH));
    }

    // One path for every request, approval and revocation. The policy calls it from any thread.
    private final Runnable changed=this::devicesChanged;
    private void policyChanged(){if(!ui.hasCallbacks(changed))ui.postDelayed(changed,300);}
    private long announced;
    void devicesChanged(){
        if(stopped.get())return;
        if(gate!=null){
            String text=tr("Sharing","공유 중");
            if(!text.equals(message)){message=text;notifyStatus();}
        }
        NetworkPolicy.Client next=HomeState.request(clients());
        NotificationManager notes=getSystemService(NotificationManager.class);
        try{
            if(next==null||deciding){
                if(announced!=0)notes.cancel(REQUEST_ID);
                announced=0;
            }else if(announced!=next.requestId){
                announced=next.requestId;
                notes.notify(REQUEST_ID,requestNotification(next));
            }
        }catch(RuntimeException ignored){ /* The request stays on the home screen. */ }
    }
    // The answer needs a comparison, so the notification opens the request and never grants access.
    private Notification requestNotification(NetworkPolicy.Client next){
        String body=(next.mac==null?"":tr("Device code ","기기 코드 ")+MacTrust.code(next.mac)+"\n")+"IP "+next.ip;
        return new Notification.Builder(this,REQUESTS).setSmallIcon(R.drawable.status)
                .setContentTitle(HomeState.asks(next,korean)).setContentText(body)
                .setStyle(new Notification.BigTextStyle().bigText(body))
                .setContentIntent(open(3,REQUEST)).setAutoCancel(true)
                .setCategory(Notification.CATEGORY_STATUS).build();
    }
    private PendingIntent open(int code,String action){
        // Bring the home screen forward without closing Settings, where unsaved changes may wait.
        return PendingIntent.getActivity(this,code,new Intent(this,MainActivity.class).setAction(action)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK|Intent.FLAG_ACTIVITY_REORDER_TO_FRONT),
                PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT);
    }
    private final LinkGuard health = new LinkGuard();
    private boolean inFlight, repairing;
    private long lastGroupCheck;
    private boolean registered, refreshGroup, groupUnavailable, batteryLimits;
    // Broadcasts are hints only. Ignore extras and verify against the active channel.
    private final BroadcastReceiver changes=new BroadcastReceiver(){
        @Override public void onReceive(Context context,Intent intent){
            if(stopped.get())return;
            String action=intent.getAction();
            if(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED.equals(action)){
                event("Device idle mode changed.","기기 유휴 모드가 변경됐어요.");
            }
            if(gate==null)return;
            if(WifiP2pManager.WIFI_P2P_CONNECTION_CHANGED_ACTION.equals(action)&&direct==null)return;
            refreshGroup=true;
            scheduleMonitor(true);
        }
    };
    private void watchChanges(){
        IntentFilter f=new IntentFilter(WifiP2pManager.WIFI_P2P_CONNECTION_CHANGED_ACTION);
        f.addAction(Intent.ACTION_SCREEN_ON);
        f.addAction(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED);
        try{
            if(Build.VERSION.SDK_INT>=33)registerReceiver(changes,f,Context.RECEIVER_NOT_EXPORTED);
            else registerReceiver(changes,f);
            registered=true;
        }catch(RuntimeException unavailable){ /* Regular checks remain enabled. */ }
    }
    private long carriedBytes, carriedKernel, carriedFallback;
    int generation(){return health.generation();}
    /** Names one opened network. Requests, codes and approvals never outlive it. */
    long session(){return readyAt;}
    boolean checking(){return health.checking();}
    private void event(String en,String ko){SharingHistory.record(this,en,ko);}
    private void notifyStatus(){
        try{getSystemService(NotificationManager.class).notify(STATUS_ID,notification());}
        catch(RuntimeException ignored){}
    }

    private final Runnable timeout=()->{
        if(repairing)retry();
        else finish(Trouble.WIFI_SLOW);
    };
    private final Runnable monitor=new Runnable(){
        public void run(){
            if(stopped.get()||gate==null)return;
            long now=SystemClock.elapsedRealtime();
            if(SessionRecovery.timerEnded(options.stopMinutes,readyAt,now)){deadline.run();return;}
            boolean limits=!RelayScreen.exempt(RelayService.this);
            if(limits!=batteryLimits){
                batteryLimits=limits;
                if(limits)event("The exemption from battery saving is off.","절전 예외가 꺼져 있어요.");
                else event("zRelay is exempt from battery saving.","절전 예외가 켜졌어요.");
            }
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
                    finish(Trouble.WIFI_OFF);
                else if(state==LinkGuard.State.PERMISSION_LOST)
                    finish(permission());
                else finish(Trouble.WIFI_CHANGED);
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
            finish(Trouble.WIFI_LOST);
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
        devicesChanged();
        address=ssid=pass=fingerprint=fullFingerprint="";
        discoveryReady=discoveryFailed=inFlight=groupUnavailable=false;
        local=null;
        attempts=0;
        message=tr("Restoring the private Wi-Fi","전용 Wi-Fi를 복구하고 있어요");
        event("Retrying saved Wi-Fi ("+health.attempts()+"/3).","고정 Wi-Fi를 복구하고 있어요 ("+health.attempts()+"/3).");
        notifyStatus();
        ui.postDelayed(()->{
            if(!health.current(token))return;
            if(!mayRestore()){
                finish(Trouble.EDITED);return;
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
        if(macTrust!=null)macTrust.codes.stop();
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
        if(i!=null&&!START.equals(i.getAction())){finish(null);return START_NOT_STICKY;}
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
                finish(null);return START_NOT_STICKY;
            }
        }else RelaySettings.clearSession(this);
        korean=options.korean;dim=options.dim;
        running=this;trouble=null;
        if(recovered)event("Android restarted the service.","Android가 공유 서비스를 다시 시작했어요.");
        else event(options.randomWifi?"Temporary Wi-Fi requested.":"Saved Wi-Fi requested.",
                options.randomWifi?"임시 Wi-Fi 시작 요청":"고정 Wi-Fi 시작 요청");
        message=recovered?tr("Restoring the private Wi-Fi","전용 Wi-Fi를 복구하고 있어요"):
                tr("Opening the private Wi-Fi","전용 Wi-Fi를 열고 있어요");
        wifi=getApplicationContext().getSystemService(WifiManager.class);cm=getSystemService(ConnectivityManager.class);
        try{
            channels();
            startForeground(STATUS_ID,notification(),ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE);
        }catch(RuntimeException e){finish(Trouble.BLOCKED_START);return START_NOT_STICKY;}
        if(wifi==null||cm==null){finish(Trouble.WIFI_RESTRICTED);return START_NOT_STICKY;}
        watchChanges();
        keepCpu.run();
        if(stopped.get())return START_NOT_STICKY;
        ui.postDelayed(timeout,options.randomWifi?35000:65000);
        worker.execute(()->{
            final RelaySettings session;
            try{session=options.withStableWifi(this);}
            catch(Exception ex){
                ui.post(()->finish(Trouble.WIFI_PASSWORD));
                return;
            }
            try{
                if(session.randomWifi)for(Endpoint e:interfaces())original.add(e.key());
                ui.post(()->{
                    if(stopped.get())return;
                    if(recovered && revision!=RelaySettings.revision(this)){finish(null);return;}
                    options=session;
                    requestWifi();
                });
            }catch(Exception ex){ui.post(()->finish(permission()));}
        });
        return restartMode();
    }
    private Notification notification(){
        int f=PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT;
        PendingIntent stop=PendingIntent.getService(this,2,new Intent(this,RelayService.class).setAction(STOP),f);
        return new Notification.Builder(this,CHANNEL).setSmallIcon(R.drawable.status)
                .setContentTitle("zRelay").setContentText(message)
                .setContentIntent(open(1,Intent.ACTION_MAIN)).setOngoing(true).setOnlyAlertOnce(true)
                .addAction(new Notification.Action.Builder(null,tr("Stop sharing","공유 종료"),stop).build()).build();
    }
    static Trouble permission(){return Build.VERSION.SDK_INT>=33?Trouble.NEARBY:Trouble.LOCATION;}
    private static Trouble direct(DirectGroup.Fault fault){
        switch(fault){
            case CLOSING: return Trouble.WIFI_CLOSING;
            case WIFI_OFF: return Trouble.WIFI_OFF;
            case SLOW: return Trouble.WIFI_SLOW;
            case PERMISSION: return permission();
            case CHANGED:
            case BUSY: return Trouble.WIFI_BUSY;
            default: return Trouble.WIFI_UNAVAILABLE;
        }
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
                        if(recovered&&!mayRestore()){finish(Trouble.EDITED);return;}
                        groupInterface=iface;
                        ssid=name;
                        pass=options.passphrase;
                        locate();
                    }
                    @Override public void failed(DirectGroup.Fault fault){
                        if(!health.current(token))return;
                        Trouble cause=direct(fault);
                        event(cause.title(false)+".",cause.title(true)+".");
                        if(repairing)retry();else finish(cause);
                    }
                    @Override public void channelLost(){
                        if(!health.current(token))return;
                        if(gate!=null)observed(LinkGuard.State.CHANNEL_LOST);
                        else if(repairing)retry();
                        else {
                            logFault(LinkGuard.State.CHANNEL_LOST);
                            finish(Trouble.WIFI_LOST);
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
                        finish(Trouble.WIFI_UNAVAILABLE);return;
                    }
                    ssid=config.getSsid();pass=config.getPassphrase();
                    locate();
                }
                @Override public void onStopped(){
                    if(stopped.get())return;
                    event("Android stopped the temporary hotspot.","Android가 임시 핫스팟을 종료했어요.");
                    finish(Trouble.WIFI_ENDED);
                }
                @Override public void onFailed(int code){
                    event("Temporary hotspot failed ("+code+").","임시 핫스팟을 열지 못했어요 ("+code+").");
                    finish(code==ERROR_INCOMPATIBLE_MODE||code==ERROR_NO_CHANNEL?Trouble.WIFI_BUSY:
                            code==ERROR_TETHERING_DISALLOWED?Trouble.WIFI_RESTRICTED:Trouble.WIFI_UNAVAILABLE);
                }
            };
            wifi.startLocalOnlyHotspot(callback,ui);
        }catch(SecurityException ex){finish(permission());}
        catch(RuntimeException ex){finish(Trouble.WIFI_BUSY);}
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
        final boolean language=korean;
        if(stopped.get())return;
        worker.execute(()->{
            LocalProxy listener=null;
            try{
                List<Endpoint> fresh=interfaces();fresh.removeIf(e->original.contains(e.key()));
                if(fresh.size()!=1){
                    ui.post(()->{
                        if(!health.current(token))return;
                        if(++attempts>=18 && repairing){retry();return;}
                        if(attempts>=18)finish(Trouble.WIFI_ADDRESS);
                        else ui.postDelayed(()->{if(health.current(token))locate();},550);
                    });
                    return;
                }
                Endpoint ep=fresh.get(0);
                NetworkPolicy policy=new NetworkPolicy(ep.ip,ep.prefix,SystemClock::elapsedRealtime,options.idleMinutes,10_000);
                SessionMeter budget=new SessionMeter(policy,options.budgetMB,SystemClock::elapsedRealtime);
                listener=new LocalProxy(ep.ip,options.port,budget,this::dial,options.http,options.https,language,options.maxSessions,
                        options.splice && budget.unmetered() ? KernelRelay.available() : null,connectDownloads(),options.extended,this::datagram,this::echo,
                        options.allApps() ? muxConnector : null);
                listener.setPace(new UploadPace(this::uploadQuestions, UploadReceipt::of));
                if(options.discovery)listener.startWpad(80);
                final LocalProxy server=listener;
                ui.post(()->{
                    if(!health.current(token)){policy.close();server.close();return;}
                    if(recovered&&!mayRestore()){
                        policy.close();server.close();
                        finish(Trouble.EDITED);return;
                    }
                    ui.removeCallbacks(timeout);
                    server.speak(korean); // The choice may have changed while the network opened.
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
                    policy.onChange(this::policyChanged);
                    devicesChanged();
                    ui.post(monitor);
                });
            }catch(Exception ex){
                if(listener!=null)listener.close();
                ui.post(()->{
                    if(!health.current(token))return;
                    if(repairing)retry();
                    else finish(Trouble.PORT);
                });
            }
        });
    }
    private void startDiscovery(Endpoint ep,NetworkPolicy policy){
        try{
            Discovery live=new Discovery(ep.ip,ep.prefix,policy,options);
            ui.post(()->{
                if(stopped.get()||gate!=policy){live.close();return;}
                discovery=live;fingerprint=live.code;fullFingerprint=live.identity.fingerprint;
                if(options.allApps()){
                    macTrust=new MacTrust(live.identity,policy,meter,new RememberedMacs(this),SystemClock::elapsedRealtime);
                    proxy.setMacResponder(macTrust);
                }
                proxy.setDiscoveryResponder(live::respond);
                live.start();
                discoveryReady=true;
            });
        }catch(Exception unavailable){
            ui.post(()->{
                if(stopped.get()||gate!=policy)return;
                discoveryFailed=true;
                event("Discovery unavailable. Restart sharing or use a web proxy.",
                        "자동 검색이 시작되지 않았어요. 공유를 다시 열거나 웹 프록시를 사용하세요.");
            });
        }
    }
    boolean wpadListening(){return proxy!=null && proxy.wpadListening();}
    boolean offline(){
        Network n=cm.getActiveNetwork();
        NetworkCapabilities cap=n==null?null:cm.getNetworkCapabilities(n);
        return cap==null||!cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET);
    }
    /** Whether this session can use the faster transfer, and how much went that way. */
    String fastTransfers(){
        LocalProxy current=proxy;
        if(current==null||!options.splice)return "";
        if(options.budgetMB>0)return tr("This session uses the standard transfer because of its data limit.","이번 공유는 데이터 한도 때문에 일반 전송을 써요.");
        if(!current.kernelEnabled())return tr("This phone does not support it.","이 휴대폰은 지원하지 않아요.");
        String moved=RelayScreen.size(carriedKernel+current.kernelBytes());
        long retries=carriedFallback+current.fallbacks();
        return tr("This session sent "+moved+" this way.","이번 공유에서 "+moved+"를 이렇게 보냈어요.")
                +(retries==0?"":tr(" It went back to the standard transfer "+retries+" times."," 일반 전송으로 "+retries+"번 돌아갔어요."));
    }
    String diagnostics(String ip){return proxy==null?"":proxy.diagnostics(ip);}
    // A binary OPEN contains one numeric address. Validate it against the
    // selected network's NAT64 prefix and bind on that very same network.
    private Network muxNetwork(InetAddress address) throws IOException {
        if (stopped.get() || !options.allApps()) throw new DialFailure(Problem.OFFLINE);
        Network n = cm.getActiveNetwork();
        NetworkCapabilities cap = n == null ? null : cm.getNetworkCapabilities(n);
        if (cap == null || !cap.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET))
            throw new DialFailure(Problem.OFFLINE);
        LinkProperties link = cm.getLinkProperties(n);
        if (link == null) throw new DialFailure(Problem.OFFLINE);
        IpPrefix prefix = link.getNat64Prefix();
        if (Upstream.candidates(new InetAddress[]{address}, prefix == null ? null : prefix.getAddress().getAddress(),
                prefix == null ? 0 : prefix.getPrefixLength()).length != 1)
            throw new DialFailure(Problem.ADDRESS);
        return n;
    }
    /** Android would store megabytes of an upload that waits for the mobile
     * network. On the laptop other connections can pass it. */
    private static void storeLittle(Socket socket){
        final int notSentLowWater=25; // TCP_NOTSENT_LOWAT in linux/tcp.h
        try(ParcelFileDescriptor copy=ParcelFileDescriptor.fromSocket(socket)){
            Os.setsockoptInt(copy.getFileDescriptor(),OsConstants.IPPROTO_TCP,notSentLowWater,128*1024);
        }catch(ErrnoException|IOException|RuntimeException unavailable){ /* The upload works without it. */ }
    }
    private final MuxServer.Connector muxConnector = new MuxServer.Connector() {
        @Override public SocketChannel tcp(InetAddress address, int port) throws IOException {
            Network n = muxNetwork(address);
            SocketChannel c = SocketChannel.open();
            try {
                n.bindSocket(c.socket());
                c.socket().setTcpNoDelay(true);
                storeLittle(c.socket());
                c.configureBlocking(false);
                c.connect(new InetSocketAddress(address, port));
                return c;
            } catch (IOException | RuntimeException e) {
                c.close();
                throw e;
            }
        }
        @Override public MuxServer.UdpRoute udp(InetAddress address, int port) throws IOException {
            Network n = muxNetwork(address);
            return new MuxServer.UdpRoute(n, new InetSocketAddress(address, port), n::bindSocket);
        }
    };

    /** The tunnel uses the same DNS server. Its answers tell how long uploads fill the mobile network. */
    private SocketChannel uploadQuestions() throws IOException {
        Network n=cm.getActiveNetwork();
        if(n==null)throw new DialFailure(Problem.OFFLINE);
        SocketChannel c=SocketChannel.open();
        try{
            n.bindSocket(c.socket());
            c.socket().setTcpNoDelay(true);
            c.configureBlocking(false);
            c.connect(new InetSocketAddress(InetAddress.getByAddress(new byte[]{1,1,1,1}),53));
            return c;
        }catch(IOException|RuntimeException failed){
            c.close();
            throw failed;
        }
    }

    private Socket dial(String host,int port) throws IOException{
        if(stopped.get()||port<1||port>65535
                ||(!options.extended && !(port==80&&options.http) && !(port==443&&options.https)))
            throw new IOException("blocked");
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
        InetAddress[] ips=resolve(n,host);
        Socket socket=connector.connect(ips,port,limit,n.getSocketFactory()::createSocket);
        if(socket!=null)return socket;
        throw new DialFailure(Problem.CONNECT);
    }
    private LocalProxy.Echo echo(String host)throws IOException{
        if(!options.extended)throw new DialFailure(Problem.ADDRESS);
        Network n=cm.getActiveNetwork();
        InetAddress address=resolve(n,host)[0];
        return ()->IcmpEcho.ping(n.getNetworkHandle(),address);
    }
    private LocalProxy.UdpEndpoint datagram(String host,int port)throws IOException{
        if(!options.extended||port<1||port>65535)throw new DialFailure(Problem.ADDRESS);
        Network n=cm.getActiveNetwork();
        InetAddress address=resolve(n,host)[0];
        DatagramSocket socket=new DatagramSocket(null);
        try {
            n.bindSocket(socket);
            socket.bind(new InetSocketAddress(0));
            return new LocalProxy.UdpEndpoint(socket,new InetSocketAddress(address,port));
        } catch (IOException|RuntimeException ex) {
            socket.close();
            throw ex;
        }
    }
    private InetAddress[] resolve(Network n,String host)throws IOException{
        if(stopped.get()||n==null)throw new DialFailure(Problem.OFFLINE);
        if(host.length()>253||host.indexOf('%')>=0)throw new DialFailure(Problem.ADDRESS);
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
        return ips;
    }
    List<NetworkPolicy.Client> clients(){return gate==null?Collections.emptyList():gate.snapshot();}
    boolean unblock(int token,NetworkPolicy.Client shown){
        if(!health.current(token)||gate==null)return false;
        synchronized(gate){return gate.matches(shown)&&gate.unblock(shown.ip);}
    }
    boolean authorizeManual(int token,NetworkPolicy.Client shown){
        return health.current(token)&&options.extended&&!options.discovery&&gate!=null
                &&meter!=null&&!meter.exhausted()&&gate.approveManual(shown);
    }
    boolean authorize(int token,NetworkPolicy.Client shown,boolean approve){
        if(!health.current(token)||gate==null)return false;
        List<String> blocked;
        synchronized(gate){
            if(!gate.matches(shown))return false;
            if(approve)return meter!=null&&!meter.exhausted()&&gate.approve(shown.ip,shown.mac);
            if(macTrust!=null)blocked=macTrust.block(shown.ip);
            else if(gate.set(shown.ip,false))blocked=Collections.singletonList(shown.ip);
            else return false;
        }
        for(String peer:blocked)proxy.disconnect(peer);
        return !blocked.isEmpty();
    }
    boolean remember(int token,NetworkPolicy.Client shown){
        if(!health.current(token)||gate==null||macTrust==null)return false;
        synchronized(gate){return gate.matches(shown)&&macTrust.remember(shown.ip,shown.mac);}
    }
    void forget(String key){
        if(macTrust==null)new RememberedMacs(this).update(key,false);
        else for(String peer:macTrust.forget(key))proxy.disconnect(peer);
    }
    /** A null reason means that a person stopped sharing. */
    void finish(Trouble reason){
        if(!stopped.compareAndSet(false,true))return;
        health.stop();
        if(registered){
            registered=false;
            try{unregisterReceiver(changes);}catch(IllegalArgumentException ignored){}
        }
        if(reason==null&&running==this)event("Sharing stopped.","공유를 종료했어요.");
        else if(reason!=null&&running==this)event("Sharing ended. See the preceding event.","공유가 종료됐어요. 직전 기록을 확인하세요.");
        // Withdraw the sticky start immediately, before waiting on any socket or radio cleanup.
        stopSelf();
        releaseCpu();
        RelaySettings.clearSession(this);
        trouble=reason;
        if(running==this)running=null;
        ui.removeCallbacks(timeout);ui.removeCallbacks(monitor);ui.removeCallbacks(deadline);
        ui.removeCallbacks(changed);
        try{getSystemService(NotificationManager.class).cancel(REQUEST_ID);}catch(RuntimeException ignored){}
        closeEndpoints();
        connector.close();
        if(direct!=null)direct.close();
        if(reservation!=null)try{reservation.close();}catch(RuntimeException ignored){}
        worker.shutdownNow();
        stopForeground(STOP_FOREGROUND_REMOVE);
    }
    @Override public void onDestroy(){finish(null);super.onDestroy();}
    // Removing the activity from Recents does not end a user-started foreground session.
    // Stop remains available through the app and the persistent notification.
}
