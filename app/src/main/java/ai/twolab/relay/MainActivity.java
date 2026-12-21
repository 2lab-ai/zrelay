package ai.twolab.relay;

import android.Manifest;
import android.app.*;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.*;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.content.res.ColorStateList;
import android.net.Uri;
import android.os.*;
import android.provider.Settings;
import android.view.*;
import android.widget.*;
import java.util.*;

abstract class RelayScreen extends Activity {
    // The hero keeps its high-contrast treatment in both system themes.
    static final int BLACK=0xff101010, WHITE=0xffffffff;
    int ink,surface,muted,soft,lineColor;
    LinearLayout content,head;
    boolean korean;
    final void openPrivacy(){
        startActivity(new Intent(this,ManifestoActivity.class).putExtra(ManifestoActivity.PRIVACY,true));
    }
    final String tr(String en, String ko){return korean?ko:en;}
    int dp(float n){return Math.round(n*getResources().getDisplayMetrics().density);}
    GradientDrawable bg(int c,int radius){
        GradientDrawable shape=new GradientDrawable();shape.setColor(c);shape.setCornerRadius(dp(radius));return shape;
    }
    LinearLayout row(LinearLayout parent,boolean vertical,int top){
        LinearLayout item=new LinearLayout(this);
        item.setOrientation(vertical?LinearLayout.VERTICAL:LinearLayout.HORIZONTAL);
        item.setGravity(vertical?Gravity.START:Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(-1,-2);p.topMargin=dp(top);
        parent.addView(item,p);return item;
    }
    LinearLayout block(LinearLayout parent,int color,int top){
        LinearLayout v=row(parent,true,top);
        GradientDrawable frame=bg(color,14);
        frame.setStroke(Math.max(1,dp(.75f)),color==BLACK?0xff292929:lineColor);
        v.setBackground(frame);
        v.setPadding(dp(18),dp(18),dp(18),dp(18));
        return v;
    }
    TextView text(LinearLayout parent,String value,int size,int color,boolean heavy,int top){
        TextView t=new TextView(this);t.setText(value);t.setTextSize(size);t.setTextColor(color);
        t.setIncludeFontPadding(false);t.setLineSpacing(dp(2),1);
        t.setTypeface(Typeface.create("sans-serif",heavy?Typeface.BOLD:Typeface.NORMAL));
        if(heavy && size>=17) {
            t.setLetterSpacing(korean?-.02f:-.03f);
            t.setAccessibilityHeading(true);
        }
        if(size<=15)t.setLineSpacing(dp(3),1f);
        boolean hor=parent.getOrientation()==LinearLayout.HORIZONTAL;
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(hor?0:-1,-2,hor?1:0);
        p.topMargin=dp(top);parent.addView(t,p);return t;
    }
    Button button(LinearLayout parent,String name,int fill,int color,View.OnClickListener action){
        Button b=new Button(this);b.setAllCaps(false);b.setText(name);b.setTextSize(15);
        b.setTextColor(color);b.setTypeface(Typeface.create("sans-serif-medium",Typeface.NORMAL));
        b.setOnClickListener(action);
        ColorStateList ripple=ColorStateList.valueOf(Color.luminance(fill)>.45?0x25000000:0x40ffffff);
        b.setBackground(new RippleDrawable(ripple,bg(fill,9),null));b.setElevation(0);b.setStateListAnimator(null);
        b.setPadding(dp(14),dp(9),dp(14),dp(9));b.setMinWidth(dp(52));b.setMinimumWidth(dp(52));
        boolean full=parent.getOrientation()==LinearLayout.VERTICAL;
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(full?-1:-2,-2);
        if(full)p.topMargin=dp(14);else p.leftMargin=dp(8);
        b.setMinimumHeight(dp(full?53:48));b.setMinHeight(dp(full?53:48));parent.addView(b,p);return b;
    }
    @Override protected void onCreate(Bundle saved){
        super.onCreate(saved);
        korean=RelaySettings.isKorean(this);
        ink=getColor(R.color.ink);
        surface=getColor(R.color.surface);
        muted=getColor(R.color.muted);
        soft=getColor(R.color.soft);
        lineColor=getColor(R.color.line);
        getWindow().setDecorFitsSystemWindows(false);
        LinearLayout frame=new LinearLayout(this);
        frame.setOrientation(LinearLayout.VERTICAL);
        frame.setBackgroundColor(getColor(R.color.paper));
        frame.setGravity(Gravity.CENTER_HORIZONTAL);
        frame.setOnApplyWindowInsetsListener((v,ins)->{
            Insets pad=ins.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.ime());
            v.setPadding(pad.left,pad.top,pad.right,pad.bottom);return ins;
        });
        head=row(frame,false,0);
        head.setPadding(dp(18),dp(8),dp(18),dp(8));
        ScrollView scroll=new ScrollView(this);scroll.setFillViewport(true);
        frame.addView(scroll,new LinearLayout.LayoutParams(-1,0,1));
        content=new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(dp(18),dp(4),dp(18),dp(28));
        scroll.addView(content,new ScrollView.LayoutParams(-1,-2));
        frame.addOnLayoutChangeListener((v,l,t,r,b,ol,ot,or,ob)->{
            int w=Math.min(r-l-v.getPaddingLeft()-v.getPaddingRight(),dp(600));
            for(View child:new View[]{head,scroll})if(w>0&&child.getLayoutParams().width!=w){
                ViewGroup.LayoutParams p=child.getLayoutParams();p.width=w;child.setLayoutParams(p);
            }
        });
        setContentView(frame);
    }
}

public final class MainActivity extends RelayScreen {
    final Handler clock=new Handler(Looper.getMainLooper());
    LinearLayout devices,pending,info,summary,fingerprintBox,rememberedBox;
    RememberedMacs remembered;
    Set<String> shownMacs=Collections.emptySet();
    RelayService renderedSession;
    TextView fingerprint,footer,wifiStatus;
    Button extend;
    ProgressBar usage;
    TextView remaining,kernelUsage;
    RelaySettings savedSettings=RelaySettings.DEFAULT;
    TextView status,headline,subline,ssid,password,endpoint,amount,guideTitle,guide,capacity,error;
    Button start,reveal,settings,checksums;
    private Button guestQr,joinQr,shortCode;
    private AlertDialog codeDialog;
    Switch allApps;
    RadioGlyph icon;
    String rendered="",lastWifi="";
    boolean showPass=false,resumed=false;
    private WifiHandoff handoff=new WifiHandoff();
    private final Runnable checkWifi=this::continueWifiStart;
    final Runnable hidePassword=()->{showPass=false;render();};
    final Map<String,TextView> counters=new LinkedHashMap<>();
    final Runnable refresh=new Runnable(){public void run(){render();clock.postDelayed(this,800);}};
    @Override protected void onCreate(Bundle saved){
        super.onCreate(saved);
        Object retained=getLastNonConfigurationInstance();
        if(retained instanceof WifiHandoff)handoff=(WifiHandoff)retained;
        text(head,"zRelay",27,ink,true,0).setLetterSpacing(-.045f);
        button(head,tr("Settings","설정"),soft,ink,v->startActivity(new Intent(this,SettingsActivity.class)));
        LinearLayout hero=block(content,BLACK,2);
        LinearLayout h=row(hero,false,0);
        status=text(h,"",14,WHITE,true,0);
        icon=new RadioGlyph();h.addView(icon,new LinearLayout.LayoutParams(dp(54),dp(38)));
        headline=text(hero,"",25,WHITE,true,9);
        subline=text(hero,"",14,0xffdedede,false,8);
        allApps=new Switch(this);
        allApps.setText(tr("All apps","모든 앱"));
        allApps.setTextColor(WHITE);
        allApps.setTextSize(16);
        allApps.setSwitchPadding(dp(12));
        allApps.setMinHeight(dp(48));
        allApps.setGravity(Gravity.CENTER_VERTICAL);
        int[][] states={{android.R.attr.state_checked},{}};
        allApps.setTrackTintList(new ColorStateList(states,new int[]{0xffa0a0a0,0xff535353}));
        allApps.setThumbTintList(new ColorStateList(states,new int[]{WHITE,0xffbbbbbb}));
        hero.addView(allApps,new LinearLayout.LayoutParams(-1,-2));
        start=button(hero,tr("Start Wi-Fi","Wi-Fi 열기"),WHITE,BLACK,v->toggle());
        allApps.setOnCheckedChangeListener((view,enabled)->{
            if(enabled==savedSettings.allApps()||RelayService.running!=null||handoff.pending()||!start.isEnabled())return;
            savedSettings=RelaySettings.setAllApps(this,enabled);
            render();
        });
        error=text(content,"",14,ink,true,13);
        error.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        settings=button(content,tr("App permissions","앱 권한 설정"),soft,ink,v->startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+getPackageName()))));
        guestQr=button(content,tr("Other phone · Wi-Fi QR","다른 휴대폰 · Wi-Fi QR"),soft,ink,v->GuestAccess.showGuest(this,RelayService.running));
        // Requests come before the saved Wi-Fi details so Allow is visible on small phones.
        pending=row(content,true,0);
        pending.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        info=block(content,surface,12);
        joinQr=button(info,tr("Mac · Show Wi-Fi QR","Mac · Wi-Fi QR 보기"),ink,surface,v->GuestAccess.showJoin(this,RelayService.running));
        shortCode=button(info,tr("Show six-digit code","6자리 코드 보기"),soft,ink,v->showShortCode());
        text(info,tr("Wi-Fi name","Wi-Fi 이름"),13,muted,false,0);ssid=text(info,"",17,ink,true,4);ssid.setTextIsSelectable(true);
        LinearLayout passrow=row(info,false,12);LinearLayout left=new LinearLayout(this);left.setOrientation(LinearLayout.VERTICAL);
        passrow.addView(left,new LinearLayout.LayoutParams(0,-2,1));
        text(left,tr("Password","암호"),13,muted,false,0);
        password=text(left,"",17,ink,false,4);password.setTypeface(Typeface.MONOSPACE);
        reveal=button(passrow,tr("Show","보기"),soft,ink,v->{
            showPass=!showPass;clock.removeCallbacks(hidePassword);
            if(showPass)clock.postDelayed(hidePassword,20000);
            render();
        });
        wifiStatus=text(info,"",12,muted,false,6);
        fingerprintBox=row(info,true,10);
        text(fingerprintBox,tr("Phone code · Terminal, Windows and Linux","휴대전화 코드 · 터미널, Windows 및 Linux"),13,muted,false,0);
        fingerprint=text(fingerprintBox,"",20,ink,true,4);
        fingerprint.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
        fingerprint.setTextIsSelectable(true);
        text(info,tr("Open on your laptop","노트북 접속 주소"),13,muted,false,12);
        endpoint=text(info,"",17,ink,true,4);endpoint.setTextIsSelectable(true);
        summary=row(content,true,18);LinearLayout line=row(summary,false,0);
        text(line,tr("Devices","기기 승인"),18,ink,true,0);
        capacity=text(line,"",14,ink,true,0);capacity.setGravity(Gravity.END);
        devices=row(summary,true,0);
        LinearLayout traffic=block(summary,surface,12);
        amount=text(traffic,"",15,ink,true,0);
        usage=new ProgressBar(this,null,android.R.attr.progressBarStyleHorizontal);
        usage.setMax(1000);
        LinearLayout.LayoutParams meter=new LinearLayout.LayoutParams(-1,dp(18));
        meter.topMargin=dp(6);
        traffic.addView(usage,meter);
        kernelUsage=text(traffic,"",13,muted,false,6);
        remaining=text(traffic,"",13,muted,false,5);
        extend=button(traffic,tr("Add 1 GB","1 GB 추가"),soft,ink,v->confirmExtra());
        text(traffic,tr("This app measures relayed data. Check your carrier app for your actual allowance.","앱이 중계한 양입니다. 남은 데이터는 통신사 앱에서 확인하세요."),12,muted,false,9);
        remembered=new RememberedMacs(this);
        rememberedBox=row(content,true,0);
        LinearLayout setup=block(content,surface,15);
        guideTitle=text(setup,tr("Setup","연결 방법"),17,ink,true,0);
        guide=text(setup,"",14,muted,false,12);guide.setLineSpacing(dp(4),1);
        button(setup,tr("Manual setup and PAC URL","수동 설정 · PAC 주소"),ink,surface,v->instructions());
        checksums=button(setup,tr("Verify Connect download","Connect 다운로드 검증"),soft,ink,v->verifyConnect());
        button(setup,tr("Privacy policy","개인정보 처리방침"),soft,ink,v->openPrivacy());
        footer=text(content,"",12,muted,false,16);
        footer.setLineSpacing(dp(3),1);
        String version="";
        try{version=" "+getPackageManager().getPackageInfo(getPackageName(),0).versionName;}
        catch(PackageManager.NameNotFoundException ignored){}
        text(content,"2lab.ai  ·  zRelay"+version,12,muted,true,15);
    }
    RelaySettings current(){
        RelayService s=RelayService.running;
        return s!=null&&s.options!=null?s.options:savedSettings;
    }
    String protocols(RelaySettings o){
        return o.http&&o.https?tr("HTTP and HTTPS","HTTP와 HTTPS"):o.http?"HTTP":"HTTPS";
    }
    void verifyConnect(){
        RelayService service=RelayService.running;
        if(service==null)return;
        ConnectDownloads catalog=service.catalog();
        List<String> names=new ArrayList<>(),hashes=new ArrayList<>();
        for(String os:new String[]{"macos","windows","linux"}){
            for(String cpu:new String[]{"arm64","amd64"}){
                ConnectDownloads.File file=catalog.archive(os,cpu);
                if(file!=null){names.add(file.name);hashes.add(file.sha256);}
            }
        }
        if(names.isEmpty())return;
        new AlertDialog.Builder(this).setTitle(tr("Select the ZIP you downloaded","다운로드한 ZIP을 선택하세요"))
            .setItems(names.toArray(new String[0]),(dialog,i)->{
                String name=names.get(i);
                String command=(name.contains("-windows-")?"Get-FileHash -Algorithm SHA256 ":
                        name.contains("-macos-")?"shasum -a 256 ":"sha256sum ")+name;
                String hint=tr("In your download folder, run this command. Only open the ZIP if all 64 digits match.",
                        "파일을 받은 폴더에서 다음 명령을 실행하세요. 아래 64자리와 모두 일치할 때만 ZIP을 여세요.");
                new AlertDialog.Builder(this).setTitle("SHA-256")
                    .setMessage(hint+"\n\n"+command+"\n\n"+hashes.get(i))
                    .setPositiveButton(tr("Done","확인"),null).show();
            }).show();
    }
    void instructions(){
        RelayService s=RelayService.running;
        RelaySettings o=current();
        String host=s==null||s.address.isEmpty()?tr("<phone IP>","<휴대전화 IP>"):s.address;
        String root="http://"+host+":"+o.port+"/";
        String tip=!korean?
                "Join the private Wi-Fi. For Mac, tap Show Wi-Fi QR, scan it in zRelay, compare the Mac device code and IP, and approve the matching Mac key on your phone. For Windows, Linux and terminal Connect, compare the Connect code and IP and tap Allow once.\n\n"+
                root+"\n\nConnect for macOS, Windows and Linux\nDownload the ZIP directly from this phone and check its SHA-256 before opening it. Mac uses the QR and signed Mac-key approval. On Windows or Linux, enter the 12-character phone code on first pairing. For All apps, match the Connect code and IP before choosing Allow once.\n\nAutomatic proxy configuration (PAC)\n"+root+"proxy.pac\n\n"+
                "Mac\nSystem Settings → Network → Wi-Fi → Details → Proxies. Turn on Automatic proxy configuration and enter the PAC URL.\n\n"+
                "Windows\nSettings → Network & internet → Proxy. Enable Use setup script and enter the PAC URL.\n\n"+
                "Manual entry\nUse "+host+" and port "+o.port+" for "+protocols(o)+".\n\n"+
                "On the other phone, scan the guest Wi-Fi QR. Save the proxy host and port or PAC URL on that Wi-Fi, then open a website. Tap Allow web for the matching IP. Only apps using the proxy can browse. Restore the previous settings when finished.":
                "먼저 노트북을 전용 Wi-Fi에 연결하세요. 다음 주소를 브라우저에서 열고 휴대전화에서 같은 IP를 승인하세요. Windows·Linux·터미널 Connect는 Connect 기기 코드와 IP를 대조한 뒤 한 번 승인하세요.\n\n"+
                root+"\n\nmacOS · Windows · Linux용 Connect\n이 주소에서 ZIP을 받아 열기 전에 SHA-256을 확인하세요. Mac은 QR과 서명된 Mac 키 승인으로 연결합니다. Windows와 Linux에서는 처음 등록할 때 휴대전화의 12자리 코드를 입력하세요. 모든 앱 연결 시 Connect 기기 코드와 IP를 확인하고 ‘한 번 승인’을 누르세요.\n\n자동 프록시 구성(PAC)\n"+root+"proxy.pac\n\n"+
                "Mac\n시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시에서 자동 프록시 구성에 위 PAC 주소를 입력하세요.\n\n"+
                "Windows\n설정 → 네트워크 및 인터넷 → 프록시에서 설정 스크립트 사용을 켜고 PAC 주소를 입력하세요.\n\n"+
                "직접 입력할 경우\n"+protocols(o)+"에 서버 "+host+", 포트 "+o.port+" 값을 지정하세요.\n\n"+
                "다른 휴대폰에서는 ‘다른 휴대폰 · Wi-Fi QR’의 QR을 스캔하세요. 해당 Wi-Fi에 프록시 서버와 포트 또는 PAC 주소를 저장한 뒤 웹사이트를 여세요. 공유하는 쪽에서 IP가 일치하는 요청에 ‘웹 승인’을 누르세요. 프록시를 따르는 앱에서만 웹을 쓸 수 있습니다. 사용 후 원래 설정으로 복원하세요.";
        if(o.allApps())tip+=tr(
                "\n\nAll apps\nAll apps is on by default. Run Connect without options, approve the matching device code and IP on the phone and allow administrator access on each connection. Background login does not request this permission. Windows needs Wintun. Linux needs systemd-resolved.",
                "\n\n모든 앱\n모든 앱은 기본으로 켜져 있습니다. Connect를 옵션 없이 실행하고 휴대전화에서 기기 코드와 IP를 대조해 승인한 뒤 연결할 때마다 관리자 권한을 허용하세요. 로그인 시 백그라운드 실행에서는 관리자 권한을 요청하지 않습니다. Windows에는 Wintun, Linux에는 systemd-resolved가 필요합니다.");
        if(o.extended)tip+=tr(
                "\n\nTCP, UDP and ping\nRun Connect with -relay "+host+":"+o.port+" and one of -tcp, -udp or -ping. For manual forwarding, turn off Auto proxy discovery, keep TCP, UDP and ping on, save and restart. Open the setup page on the laptop. For the matching IP, choose Manual laptop access → Allow all ports before granting web access.",
                "\n\nTCP·UDP와 ping\nConnect 실행 시 -relay "+host+":"+o.port+" 뒤에 -tcp, -udp, -ping 중 하나를 지정하세요. 수동 전달은 프록시 자동 검색을 끄고 TCP·UDP와 ping을 켠 뒤 저장하고 공유를 다시 시작하세요. 노트북에서 안내 페이지를 열고 웹 승인 전에 IP를 대조해 노트북 수동 승인 → 모든 포트 허용을 누르세요.");
        if(o.discovery)tip+=tr(
                "\n\nzRelay Connect options for macOS and Windows\nAfter pairing, run Connect with -autostart enable for startup at next login. Use -autostart disable to remove it.\n\nUse -system to configure the system proxy after confirmation. Use -restore after an unexpected shutdown. If discovery fails, try -host "+host+".",
                "\n\nmacOS와 Windows용 zRelay Connect 실행 옵션\n최초 등록 후 Connect에 -autostart enable 옵션을 주면 다음 로그인부터 자동 실행됩니다. 해제는 -autostart disable입니다.\n\n-system은 확인 후 시스템 프록시를 설정하고 -restore는 비정상 종료 뒤 설정을 복원합니다. 자동 탐색에 실패하면 -host "+host+" 옵션을 사용하세요.");
        new AlertDialog.Builder(this).setTitle(tr("Laptop setup","노트북에서 설정하기")).setMessage(tip).setPositiveButton(tr("OK","확인"),null).show();
    }
    void toggle(){
        RelayService r=RelayService.running;
        if(r!=null||handoff.pending()){
            handoff.cancel();
            clock.removeCallbacks(checkWifi);
            if(r!=null)r.finish("");
            render();return;
        }
        RelaySettings options=RelaySettings.load(this);
        if(SharingNotice.required(options.noticeAccepted(this),hasWifiPermission())){
            showNotice(options);
            return;
        }
        requestAccess();
    }
    private void showNotice(RelaySettings options){
        String body=new SharingNotice(korean).message(Build.VERSION.SDK_INT>=33,options.discovery,options.http,options.extended);
        new AlertDialog.Builder(this).setTitle(options.allApps()
                ?tr("Share your connection?","인터넷을 공유할까요?")
                :options.extended?tr("Allow TCP, UDP and ping?","TCP·UDP와 ping을 허용할까요?")
                :tr("Use your phone as a web proxy?","휴대전화를 웹 프록시로 사용하시겠어요?"))
                .setMessage(body)
                .setNegativeButton(tr("Cancel","취소"),null)
                .setNeutralButton(tr("Privacy","처리방침"),(d,w)->openPrivacy())
                .setPositiveButton(tr("Agree and start","동의하고 시작"),(d,w)->{
                    options.acceptNotice(this);
                    requestAccess();
                }).show();
    }
    private String wifiPermission(){
        return Build.VERSION.SDK_INT>=33?Manifest.permission.NEARBY_WIFI_DEVICES:Manifest.permission.ACCESS_FINE_LOCATION;
    }
    private boolean hasWifiPermission(){
        return checkSelfPermission(wifiPermission())==PackageManager.PERMISSION_GRANTED;
    }
    private void requestAccess(){
        boolean granted=hasWifiPermission();
        handoff.begin(RelaySettings.revision(this),granted,SystemClock.elapsedRealtime());
        RelayService.lastError="";
        if(!granted){
            String required=wifiPermission();
            if(Build.VERSION.SDK_INT>=33)requestPermissions(new String[]{required,Manifest.permission.POST_NOTIFICATIONS},8);
            else requestPermissions(new String[]{Manifest.permission.ACCESS_COARSE_LOCATION,required},8);
        }else continueWifiStart();
    }
    // Retain only the pending tap across rotation. A cold launch never resumes a request.
    @Override public Object onRetainNonConfigurationInstance(){return handoff;}
    private String wifiInstruction(WifiHandoff.Link link){
        return link==WifiHandoff.Link.OFF
                ?tr("Turn on Wi-Fi without joining a network, then return.","다른 네트워크에 연결하지 말고 Wi-Fi만 켠 뒤 돌아오세요.")
                :tr("Leave Wi-Fi on. Tap the current network, disconnect and return.","Wi-Fi는 켜 두고 현재 네트워크에서 ‘연결 해제’ 후 돌아오세요.");
    }
    private void openWifiSettings(WifiHandoff.Link link){
        // Android does not allow ordinary apps targeting API 29+ to disconnect another network.
        for(String action:new String[]{Settings.ACTION_WIFI_SETTINGS,Settings.Panel.ACTION_WIFI}){
            try{
                startActivity(new Intent(action));
                Toast.makeText(this,wifiInstruction(link),Toast.LENGTH_LONG).show();
                return;
            }catch(ActivityNotFoundException|SecurityException unavailable){ /* Try the other system UI. */ }
        }
        handoff.cancel();
        RelayService.lastError=tr("Open Android Wi-Fi settings. ","Android Wi-Fi 설정을 여세요. ")+wifiInstruction(link);
    }
    private void continueWifiStart(){
        clock.removeCallbacks(checkWifi);
        if(!resumed||!handoff.checking())return;
        RelaySettings options=RelaySettings.load(this);
        boolean allowed=RelayService.running==null&&hasWifiPermission()&&options.noticeAccepted(this);
        WifiHandoff.Link link=allowed?WifiHandoffNetwork.read(this,options.randomWifi):WifiHandoff.Link.UNKNOWN;
        switch(handoff.check(link,RelaySettings.revision(this),allowed,SystemClock.elapsedRealtime())){
            case OPEN_SETTINGS: openWifiSettings(link);break;
            case RETRY: clock.postDelayed(checkWifi,200);break;
            case STOP:
                if(RelayService.running==null)RelayService.lastError=
                        link==WifiHandoff.Link.CONNECTED||link==WifiHandoff.Link.OFF
                        ?wifiInstruction(link)
                        :tr("Sharing did not start. Check Wi-Fi and app permissions, then retry.",
                            "공유를 시작하지 못했어요. Wi-Fi와 앱 권한을 확인한 뒤 다시 시도하세요.");
                break;
            case START: launch();break;
            default: return;
        }
        render();
    }
    private void launch(){
        try{
            RelayService.lastError="";
            startForegroundService(new Intent(this,RelayService.class).setAction(RelayService.START));
            allApps.setEnabled(false);start.setEnabled(false);clock.postDelayed(()->{start.setEnabled(true);render();},750);
        }catch(RuntimeException ex){
            RelayService.lastError=tr("Could not start sharing. Check permissions while the app is open.","서비스를 시작하지 못했어요. 앱을 연 상태에서 권한을 확인하세요.");render();
        }
    }
    @Override public void onRequestPermissionsResult(int code,String[] names,int[] grants){
        super.onRequestPermissionsResult(code,names,grants);
        if(code!=8||!handoff.pending())return;
        boolean granted=hasWifiPermission();
        handoff.permissionResult(granted);
        if(granted)continueWifiStart();
        else{RelayService.lastError=Build.VERSION.SDK_INT>=33?tr("Allow the Nearby devices permission to start Wi-Fi.","Wi-Fi를 열려면 주변 기기 권한을 허용하세요."):tr("On Android 11 and 12, allow precise location permission and turn on location services.","Android 11·12에서 Wi-Fi를 열려면 정확한 위치 권한과 위치 서비스가 필요합니다.");render();}
    }
    @Override protected void onResume(){
        super.onResume();
        savedSettings=RelaySettings.load(this);
        if(savedSettings.korean!=korean){
            // Do not leave error text from the previous language in a recreated activity.
            if(RelayService.running==null)RelayService.lastError="";
            recreate();
            return;
        }
        resumed=true;
        // Wi-Fi settings has no reliable result code. Re-read state even if a broadcast was missed.
        handoff.returned(SystemClock.elapsedRealtime());
        continueWifiStart();
        clock.removeCallbacks(refresh);refresh.run();
    }
    @Override protected void onPause(){
        resumed=false;
        if(codeDialog!=null)codeDialog.dismiss();
        clock.removeCallbacks(checkWifi);
        clock.removeCallbacks(refresh);clock.removeCallbacks(hidePassword);
        showPass=false;password.setText("••••••••");super.onPause();
    }
    private void showShortCode(){
        RelayService r=RelayService.running;
        if(r==null||r.checking()||r.remainingBytes()==0||codeDialog!=null)return;
        ApprovalCode code=r.approvalCode();
        if(code==null)return;
        int generation=r.generation();
        AlertDialog dialog=new AlertDialog.Builder(this)
                .setTitle(tr("Confirm this phone","이 휴대폰 확인"))
                .setMessage("")
                .setPositiveButton(tr("Close","닫기"),null).create();
        codeDialog=dialog;
        code.start();
        Runnable refreshCode=new Runnable(){
            public void run(){
                if(codeDialog!=dialog)return;
                String digits=code.display();
                if(!resumed||digits==null||r!=RelayService.running||r.generation()!=generation
                        ||r.approvalCode()!=code||r.remainingBytes()==0||r.checking()){
                    dialog.dismiss();return;
                }
                dialog.setMessage(digits+"    ·    "+code.remaining()+tr(" s","초")+tr(
                        "\n\nOn your Mac, choose Use six-digit code. The code changes every 30 seconds. Check the Mac request here before allowing access.",
                        "\n\nMac에서 ‘6자리 코드로 확인’을 선택하세요. 코드는 30초마다 바뀝니다. 이 화면으로 돌아와 Mac 요청을 확인한 뒤 승인하세요."));
                clock.postDelayed(this,500);
            }
        };
        dialog.setOnDismissListener(d->{
            clock.removeCallbacks(refreshCode);
            code.stop();
            codeDialog=null;
        });
        dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        dialog.show();
        refreshCode.run();
    }
    static String size(long x){
        if(x<1000)return x+" B";
        String[] units={"kB","MB","GB","TB"};int i=0;double v=x/1000d;
        while(v>=1000&&i<units.length-1){v/=1000;i++;}
        return String.format(Locale.ROOT,"%.2f %s",v,units[i]);
    }
    static void set(TextView v,String s){if(!s.contentEquals(v.getText()))v.setText(s);}
    void render(){
        RelayService r=RelayService.running;
        boolean on=r!=null, ready=on&&!r.address.isEmpty(), failed=!on&&!RelayService.lastError.isEmpty();
        if(!ready||!lastWifi.equals(r.ssid))showPass=false;
        lastWifi=ready?r.ssid:"";
        if(!showPass)set(password,"••••••••");
        if (showPass&&(getWindow().getAttributes().flags & WindowManager.LayoutParams.FLAG_SECURE)==0) getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        else if (!showPass&&(getWindow().getAttributes().flags & WindowManager.LayoutParams.FLAG_SECURE)!=0) getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        error.setVisibility(failed?View.VISIBLE:View.GONE);set(error,RelayService.lastError);
        settings.setVisibility(failed&&(RelayService.lastError.contains("권한")||RelayService.lastError.toLowerCase(Locale.ROOT).contains("permission"))?View.VISIBLE:View.GONE);
        long left=ready?r.remainingBytes():-1;
        boolean paused=ready&&left==0;
        boolean checking=ready&&r.checking();
        set(status,checking||handoff.pending()?tr("◌  Checking","◌  확인 중"):paused?tr("●  Paused","●  중계 일시정지"):on?(ready?tr("●  Sharing","●  공유 중"):tr("◌  Starting","◌  준비 중")):tr("○  Off","○  꺼짐"));
        RelaySettings o=current();
        allApps.setVisibility(on?View.GONE:View.VISIBLE);
        allApps.setEnabled(!on&&!handoff.pending()&&start.isEnabled());
        allApps.setChecked(savedSettings.allApps());
        guestQr.setVisibility(ready&&!handoff.pending()?View.VISIBLE:View.GONE);
        guestQr.setEnabled(ready&&!checking&&!paused);
        set(joinQr,o.allApps()?tr("Mac · Show Wi-Fi QR","Mac · Wi-Fi QR 보기"):tr("Laptop · Show Wi-Fi QR","노트북 · Wi-Fi QR 보기"));
        joinQr.setEnabled(ready&&!checking&&!paused);
        shortCode.setVisibility(ready&&r.approvalCode()!=null?View.VISIBLE:View.GONE);
        shortCode.setEnabled(ready&&!checking&&!paused);
        set(headline,checking?tr("Checking private Wi-Fi","전용 Wi-Fi 재확인 중"):paused?tr("Session limit reached","공유 한도에 도달했어요"):on?(ready?tr("Private Wi-Fi is ready","전용 Wi-Fi 연결 가능"):r.message):
                o.allApps()?tr("Share internet","인터넷 공유"):
                o.extended?tr("Laptop proxy","노트북 프록시"):tr("Laptop web proxy","노트북 웹 프록시"));
        set(wifiStatus,o.randomWifi?tr("Temporary credentials for this session","이번 공유에만 쓰는 임시 이름과 암호"):
                tr("Saved name and password · reused next time","저장된 이름과 암호 · 다음 공유에도 유지"));
        boolean helper=ready?r.discoveryReady&&o.discovery:o.discovery;
        String connectionMode=helper?tr("Auto setup","자동 설정"):tr("Manual setup","수동 설정");
        set(subline,handoff.pending()?tr("Checking Wi-Fi before sharing…","공유 전 Wi-Fi 연결을 확인하고 있어요."):checking?tr("Waiting to verify the network before new connections.","Wi-Fi를 확인한 뒤 새 연결을 받을게요."):paused?tr("Add 1 GB below to resume sharing.","아래에서 1 GB를 추가하면 다시 연결할 수 있어요."):
                !on&&o.allApps()?tr("Use Connect on a laptop or a Wi-Fi QR and proxy on another phone.","노트북은 Connect로, 다른 휴대폰은 QR과 웹 프록시로 연결하세요."):
                !on?connectionMode+"  ·  "+protocols(o):
                !ready?tr("Waiting for the network address…","주소가 나타날 때까지 잠시 기다려 주세요."):
                r.discoveryFailed?tr("Discovery failed. Restart sharing for Mac or use the web proxy.","자동 검색이 실패했어요. 공유를 다시 열거나 웹 프록시를 사용하세요."):
                r.recovered&&r.clients().isEmpty()?tr("Wi-Fi restored. Check device approvals.","Wi-Fi를 복구했어요. 기기 승인을 확인하세요."):
                (helper&&o.allApps()?tr("All apps  ·  ","모든 앱  ·  "):"")+r.routeLabel());
        set(start,!on&&!handoff.pending()?tr("Start Wi-Fi","Wi-Fi 열기"):ready?tr("Stop sharing","공유 종료"):tr("Cancel","취소"));
        info.setVisibility(ready?View.VISIBLE:View.GONE);summary.setVisibility(ready?View.VISIBLE:View.GONE);
        fingerprintBox.setVisibility(ready&&helper?View.VISIBLE:View.GONE);
        set(fingerprint,ready&&helper&&r.fingerprint!=null?r.fingerprint:"");
        String mode=o.randomWifi?tr("Temporary Wi-Fi","임시 Wi-Fi"):tr("Saved Wi-Fi","고정 Wi-Fi");
        if(o.extended)mode+=tr(" · TCP, UDP and ping"," · TCP·UDP와 ping");
        if(o.keepAwake)mode+=tr(" · Keep sharing when locked"," · 잠금 중 공유 유지");
        set(footer,mode+"\n"+(!korean?
                (o.idleMinutes==0?"Approvals last until revoked or sharing ends. ":
                        "Approval expires after "+o.idleMinutes+" min of inactivity. ")+
                "Swiping this app away keeps sharing on. Use Stop sharing to end it. "+
                (o.stopMinutes==0?"":"Sharing stops after "+o.stopMinutes+" min. ")+
                "Use only where sharing is allowed. Data charges and carrier limits may apply.":
                (o.idleMinutes==0?"차단하거나 공유를 종료할 때까지 IP 승인을 유지합니다. ":
                        o.idleMinutes+"분간 통신이 없으면 IP 승인이 만료됩니다. ")+
                "최근 앱에서 닫아도 공유는 계속됩니다. 끄려면 ‘공유 종료’를 누르세요. "+
                (o.stopMinutes==0?"":"공유 시작 "+o.stopMinutes+"분 후 종료됩니다. ")+
                "공유가 허용된 회선에서만 사용하세요. 데이터 요금과 공유 한도가 적용될 수 있어요."));
        boolean full=helper&&o.extended;
        set(guideTitle,full?tr("Connect all apps","모든 앱 연결하기"):helper?tr("Automatic setup","노트북 자동 설정"):o.discovery?tr("Connect unavailable","Connect를 시작할 수 없어요"):tr("Manual setup","노트북 수동 설정"));
        String steps;
        if(full){
            steps=ready?tr(
                    "1   Tap Show Wi-Fi QR. In the Mac menu bar, choose Scan Wi-Fi QR code. If your Mac has already joined, open zRelay on it.\n\n2   Match the Mac device code and IP. Tap Allow once on this phone.\n\n3   Allow the macOS network prompt. Check for Connected · All apps on your Mac.",
                    "1   ‘Wi-Fi QR 보기’를 누르고 Mac 메뉴 막대에서 ‘Wi-Fi QR 코드 스캔’을 선택하세요. 이미 연결된 Mac에서는 zRelay만 여세요.\n\n2   Mac 기기 코드와 IP를 대조한 뒤 이 휴대폰에서 ‘한 번 승인’을 누르세요.\n\n3   Mac에서 네트워크 권한을 허용하고 ‘연결됨 · 모든 앱’을 확인하세요.")
                    :tr("1   Turn on mobile data and tap Start Wi-Fi. If Android opens Wi-Fi settings, disconnect from the current network. Leave Wi-Fi on and return here.\n\n2   Scan the Wi-Fi QR in zRelay on your Mac, then check the Mac request on this phone and tap Allow once.",
                    "1   모바일 데이터를 켜고 ‘Wi-Fi 열기’를 누르세요. Wi-Fi 설정이 열리면 현재 네트워크 연결만 해제하고 돌아오세요. Wi-Fi는 켜 두세요.\n\n2   Mac의 zRelay에서 Wi-Fi QR 코드를 스캔하고 이 휴대폰에서 기기 정보를 확인한 뒤 ‘한 번 승인’을 누르세요.");
            steps+=tr("\n\nFor a second phone, choose Other phone · Wi-Fi QR. Scan, save the Wi-Fi proxy once and open a website. Match the IP and tap Allow web.",
                      "\n\n다른 휴대폰은 ‘다른 휴대폰 · Wi-Fi QR’에서 QR로 연결하세요. 처음에 Wi-Fi 프록시를 저장하고 사이트를 여세요. IP를 대조한 뒤 ‘웹 승인’을 누르세요.");
        }else if(!korean){
            steps=ready?"1   Join the Wi-Fi shown above. Stay connected even if it says “No internet.”":
                    (o.randomWifi?"1   Turn on mobile data and turn off your regular hotspot. Other devices will disconnect.":
                    "1   Turn on Wi-Fi and mobile data. Turn off the regular hotspot first. Other devices will disconnect.");
            if(helper){
                steps+="\n\n2   Open the setup address on your laptop. Approve its IP here and download Connect directly from this phone.";
                steps+="\n\n3   Verify the ZIP and run Connect. Enter the 12-character phone code on first pairing. Use Allow web for a dedicated browser.";
                if(full){
                    steps+="\n\n4   Allow administrator access on the laptop each time. Connect routes public TCP, UDP and ping (ICMP Echo) automatically. It sets Cloudflare DNS (1.1.1.1 and 1.0.0.1).";
                    steps+="\n\nOn Mac, open zRelay.command and choose Set up automatically. Match the Mac device code and IP here, then tap Remember this Mac to skip phone approval on future connections.\n\nWindows needs Wintun. Linux needs systemd-resolved. On those systems, run Connect after login.";
                }else{
                    if(o.openPage)steps+=" The setup page opens automatically.";
                    steps+="\n\nThe separate Chrome or Edge window closes on disconnect. Save your work first.";
                }
            }else{
                steps+="\n\n2   Open the phone’s setup address in a browser and approve the laptop IP here.";
                steps+="\n\n3   Set "+protocols(o)+" to "+(ready?r.address:"the IP shown here")+" on port "+o.port+".";
            }
        }else{
            steps=ready?"1   표시된 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요.":
                    (o.randomWifi?"1   모바일 데이터를 켜고 기본 핫스팟을 끄세요. 기존 연결이 끊깁니다.":
                    "1   Wi-Fi와 모바일 데이터를 켜고 기본 핫스팟을 끄세요. 기존 연결이 끊깁니다.");
            if(helper){
                steps+="\n\n2   노트북에서 접속 주소를 여세요. 여기서 노트북 IP를 승인하고 노트북에서 Connect를 받으세요.";
                steps+="\n\n3   ZIP을 검증한 뒤 압축을 풀고 Connect를 실행하세요. 처음 등록할 때 휴대전화의 12자리 코드를 입력하세요. 전용 브라우저는 웹 승인을 사용하세요.";
                if(full){
                    steps+="\n\n4   연결할 때마다 노트북에서 관리자 권한을 허용하세요. Connect가 공인 주소로 향하는 TCP·UDP와 ping(ICMP Echo)을 자동으로 중계하고 Cloudflare DNS(1.1.1.1 및 1.0.0.1)를 설정합니다.";
                    steps+="\n\nMac에서는 zRelay.command를 열고 ‘자동 설정’을 선택하세요. 여기서 Mac 기기 코드와 IP가 일치하는지 확인한 뒤 ‘이 Mac 기억’을 누르면 다음부터 휴대전화 승인을 생략할 수 있어요.\n\nWindows에는 Wintun, Linux에는 systemd-resolved가 필요합니다. 두 운영체제에서는 로그인 후 Connect를 직접 실행하세요.";
                }else{
                    if(o.openPage)steps+=" 연결 안내가 자동으로 열립니다.";
                    steps+="\n\n별도 Chrome 또는 Edge 창은 연결이 끊기면 닫힙니다. 먼저 작업을 저장하세요.";
                }
            }else{
                steps+="\n\n2   브라우저에서 "+(ready?"위 접속 주소를":"Wi-Fi를 연 뒤 표시되는 주소를")+" 열고 휴대전화에서 승인하세요.";
                steps+="\n\n3   "+protocols(o)+" 프록시 서버에 "+(ready?r.address:"앱에 표시된 IP")+", 포트에 "+o.port+" 값을 입력하세요.";
            }
        }
        if(ready && o.discovery && !full){
            steps+="\n\n"+(r.wpadListening()
                    ?tr("WPAD file available on port 80. Your network must point the laptop to this phone.",
                        "80번 포트에서 WPAD 파일을 제공합니다. 네트워크에서 이 휴대전화를 검색할 수 있도록 설정해야 합니다.")
                    :tr("WPAD port 80 unavailable. You can enter the PAC URL from the setup page.",
                        "WPAD용 80번 포트를 사용할 수 없어요. 연결 안내 페이지의 PAC 주소를 입력할 수 있습니다."));
        }
        if(!o.discovery)steps+=tr(
                "\n\nIf you turned All apps off, enable it before starting Wi-Fi and run Connect on your laptop. For browser-only setup, keep it off, enable Auto proxy discovery in Settings and leave TCP, UDP and ping off.",
                "\n\n‘모든 앱’을 껐다면 Wi-Fi를 열기 전에 다시 켜고 노트북에서 Connect를 실행하세요. 브라우저만 자동 설정하려면 꺼 둔 상태에서 설정의 ‘프록시 자동 검색’을 켜고 ‘TCP·UDP와 ping’을 끄세요.");
        checksums.setVisibility(ready&&r.catalog().available()?View.VISIBLE:View.GONE);
        set(guide,steps);
        Set<String> keys=remembered.keys();
        if(!keys.equals(shownMacs)){
            shownMacs=keys;
            rememberedBox.removeAllViews();
            if(!keys.isEmpty()){
                LinearLayout group=block(rememberedBox,surface,12);
                text(group,tr("Remembered Macs","기억한 Mac"),17,ink,true,0);
                text(group,tr("Forgetting a Mac also blocks its current connection.",
                        "Mac을 잊으면 이 기기의 현재 연결도 차단합니다."),13,muted,false,5);
                for(String key:new TreeSet<>(keys)){
                    LinearLayout item=row(group,false,8);
                    text(item,MacTrust.code(key),16,ink,true,0);
                    button(item,tr("Forget","잊기"),soft,ink,v->{
                        RelayService live=RelayService.running;
                        if(live!=null)live.forget(key);else remembered.update(key,false);
                        render();
                    });
                }
            }
        }
        if(!ready){
            rendered="";renderedSession=null;pending.removeAllViews();counters.clear();devices.removeAllViews();ssid.setText("");endpoint.setText("");return;
        }
        set(ssid,r.ssid);set(password,showPass?r.pass:"••••••••");set(reveal,showPass?tr("Hide","숨기기"):tr("Show","보기"));
        set(endpoint,"http://"+r.address+":"+o.port+"/");
        List<NetworkPolicy.Client> list=r.clients();
        int generation=r.generation();
        StringBuilder key=new StringBuilder("live").append(generation).append(checking).append(paused).append(keys);int count=0;
        for(NetworkPolicy.Client c:list){
            key.append('/').append(c.ip).append('/').append(c.state).append(c.mac).append(c.keyGrant)
                    .append(c.scope).append(c.temporary).append(c.requestId);
            if(c.state==NetworkPolicy.ALLOWED&&!c.needsApproval())count++;
        }
        set(capacity,tr("Approved  ·  ","승인됨  ·  ")+count);
        long total=r.totalBytes();
        set(amount,tr("Session usage   ","이번 공유에서 사용   ")+size(total));
        set(kernelUsage,r.kernelSummary());
        usage.setVisibility(left<0?View.GONE:View.VISIBLE);
        extend.setVisibility(left<0?View.GONE:View.VISIBLE);
        if(left>=0)usage.setProgress((int)(1000d*total/Math.max(1L,total+left)));
        remaining.setTextColor(paused?ink:muted);
        set(remaining,left<0?tr("No app limit","앱 한도 없음"):paused?tr("Paused at your limit","한도 소진으로 일시정지"):tr("Remaining   ","남은 양   ")+size(left)+"  /  "+size(total+left));
        if(renderedSession!=r||!rendered.equals(key.toString())){
            renderedSession=r;
            pending.removeAllViews();
            rendered=key.toString();devices.removeAllViews();counters.clear();
            if(list.isEmpty())text(devices,tr("Connection requests will appear here.","기기에서 연결을 요청하면 여기에 표시됩니다."),14,muted,false,9);
            for(NetworkPolicy.Client c:list){
                boolean waiting=c.needsApproval();
                LinearLayout card=block(waiting?pending:devices,surface,10);
                if(waiting)text(card,c.mac==null?tr("Match the IP on your device","접속한 기기의 IP와 비교하세요"):
                        c.temporary?tr("Check the Connect code and IP","Connect 기기 코드와 IP를 확인하세요"):
                        tr("Check the Mac code and IP","Mac의 기기 코드와 IP를 확인하세요"),13,muted,false,0);
                if(o.extended&&c.mac!=null&&waiting)
                    text(card,tr("Approval allows all TCP and UDP ports and ping.","승인하면 모든 TCP·UDP 포트와 ping을 허용합니다."),13,ink,true,4);
                if(c.mac==null&&waiting)
                    text(card,tr("Web only · ","웹 전용 · ")+protocols(o),14,ink,true,4);
                text(card,c.ip,waiting?21:17,ink,true,waiting?5:0);
                if(c.mac!=null){
                    String codeLabel=c.temporary?tr("Connect code  ","Connect 기기 코드  "):tr("Mac device code  ","Mac 기기 코드  ");
                    text(card,codeLabel+MacTrust.code(c.mac),15,ink,true,5);
                    if(!c.temporary&&keys.contains(c.mac))text(card,tr("Blocking also forgets this Mac.",
                            "차단하면 이 Mac의 등록도 해제됩니다."),13,muted,false,4);
                }
                if(!waiting)counters.put(c.ip,text(card,"",13,muted,false,4));
                LinearLayout actions=row(card,false,9);
                boolean blocked=c.state==NetworkPolicy.DENIED;
                text(actions,waiting?(c.mac!=null&&!c.temporary?tr("Mac pending","Mac 승인 대기"):tr("Pending","승인 대기")):
                        blocked?tr("Blocked","차단됨"):c.scope==NetworkPolicy.Scope.WEB?tr("Web only","웹 전용"):tr("Allowed","승인됨"),14,blocked?muted:ink,true,0);
                if(blocked&&!checking)button(actions,tr("Unblock","차단 해제"),soft,ink,v->{
                    if(r==RelayService.running&&r.unblock(generation,c))
                        Toast.makeText(this,tr("Retry on the device and check the new request.","기기에서 연결을 다시 시도한 뒤 새 요청을 확인하세요."),Toast.LENGTH_SHORT).show();
                    render();
                });
                if(!blocked)button(actions,tr("Block","차단"),soft,ink,v->change(r,generation,c,false));
                if(waiting&&!checking&&!paused)
                    button(actions,c.mac==null?tr("Allow web","웹 승인"):tr("Allow once","한 번 승인"),ink,surface,v->change(r,generation,c,true));
                if(waiting&&!checking&&!paused&&o.extended&&!o.discovery&&c.mac==null)
                    button(card,tr("Manual laptop access…","노트북 수동 승인…"),soft,ink,v->confirmManual(r,generation,c));
                if(c.mac!=null&&!c.temporary&&!blocked&&!checking&&!paused&&!keys.contains(c.mac))
                    button(card,tr("Remember this Mac","이 Mac 기억"),soft,ink,v->confirmMac(r,generation,c));
            }
        }
        for(NetworkPolicy.Client c:list)if(!c.needsApproval())set(counters.get(c.ip),tr("Down ","받음 ")+size(c.rx)+tr("    Up ","    보냄 ")+size(c.tx)
                +(c.state==NetworkPolicy.ALLOWED?"\n"+r.diagnostics(c.ip):""));
    }
    void confirmManual(RelayService source,int generation,NetworkPolicy.Client client){
        new AlertDialog.Builder(this).setTitle(tr("Allow all ports for this laptop?","이 노트북에 모든 포트를 허용할까요?"))
                .setMessage(client.ip+"\n\n"+tr(
                        "Check the IP on your laptop. Without discovery, this grants that IP access to all public TCP and UDP ports and ping for this session. For another phone, cancel and choose Allow web.",
                        "노트북의 IP와 일치하는지 확인하세요. 자동 검색이 꺼져 있어 이번 공유 중 이 IP에 공인 주소의 모든 TCP·UDP 포트와 ping을 허용합니다. 다른 휴대폰은 취소 후 ‘웹 승인’을 누르세요."))
                .setNegativeButton(tr("Cancel","취소"),null)
                .setPositiveButton(tr("Allow all ports","모든 포트 허용"),(dialog,which)->{
                    if(source!=RelayService.running||!source.authorizeManual(generation,client))
                        Toast.makeText(this,tr("Request changed. Check the IP again.","요청이 바뀌었습니다. IP를 다시 확인하세요."),Toast.LENGTH_SHORT).show();
                    render();
                }).show();
    }
    void confirmMac(RelayService source,int generation,NetworkPolicy.Client client){
        new AlertDialog.Builder(this).setTitle(tr("Match the Mac device code","Mac 기기 코드를 대조하세요"))
                .setMessage(client.ip+"  ·  "+MacTrust.code(client.mac)+"\n\n"+tr(
                        "Check both values in Connect on your Mac. If they match, save its public key fingerprint on this phone. This Mac can then reconnect in All apps mode without another phone approval.",
                        "Mac의 Connect에 표시된 IP와 기기 코드가 모두 일치할 때만 승인하세요. 이 휴대전화에 공개키 지문을 저장하면 다음부터 ‘모든 앱’에서 휴대전화 승인 없이 재연결할 수 있어요."))
                .setNegativeButton(tr("Cancel","취소"),null)
                .setPositiveButton(tr("Remember and allow","기억하고 승인"),(dialog,which)->{
                    if(source!=RelayService.running||!source.remember(generation,client))
                        Toast.makeText(this,tr("Check the device code and try again.","기기 코드를 확인하고 다시 시도하세요."),Toast.LENGTH_SHORT).show();
                    render();
                }).show();
    }
    void confirmExtra(){
        RelayService r=RelayService.running;
        if(r==null||r.remainingBytes()<0)return;
        new AlertDialog.Builder(this).setTitle(tr("Add 1 GB to this session?","이번 공유에 1 GB를 추가할까요?"))
                .setMessage(tr("This raises the app limit for this session only. Your carrier allowance stays the same.","앱에서 허용하는 한도만 늘어납니다. 통신사 공유 가능량은 늘어나지 않습니다. 다음 공유에는 저장한 한도가 적용됩니다."))
                .setNegativeButton(tr("Cancel","취소"),null)
                .setPositiveButton(tr("Add 1 GB","1 GB 추가"),(dialog,which)->{
                    if(r==RelayService.running&&r.remainingBytes()>=0){r.addGB();render();}
                }).show();
    }
    void change(RelayService source,int generation,NetworkPolicy.Client client,boolean approve){
        if(source!=RelayService.running||!source.authorize(generation,client,approve))
            Toast.makeText(this,tr("Check the pending requests and try again.","대기 목록을 확인하고 다시 시도하세요."),Toast.LENGTH_SHORT).show();
        render();
    }
    private final class RadioGlyph extends View{
        final Paint glyph=new Paint(Paint.ANTI_ALIAS_FLAG);
        RadioGlyph(){super(MainActivity.this);}
        @Override protected void onDraw(Canvas canvas){
            float x=getWidth()*.5f,y=getHeight()-dp(5);
            glyph.setColor(WHITE);glyph.setStyle(Paint.Style.STROKE);glyph.setStrokeCap(Paint.Cap.ROUND);glyph.setStrokeWidth(dp(2.5f));
            for(int i=0;i<3;i++){float r=dp(11+10*i);canvas.drawArc(x-r,y-r,x+r,y+r,225,90,false,glyph);}
            glyph.setStyle(Paint.Style.FILL);canvas.drawCircle(x,y,dp(3),glyph);
        }
    }
}
