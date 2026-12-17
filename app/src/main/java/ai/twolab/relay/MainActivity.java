package ai.twolab.relay;

import android.Manifest;
import android.app.*;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.*;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.os.*;
import android.provider.Settings;
import android.view.*;
import android.widget.*;
import java.util.*;

public final class MainActivity extends Activity {
    static final int PAPER=0xfff7f8f6,INK=0xff131b18,WHITE=0xffffffff,
            FADE=0xff53645c, GREEN=0xff126046, MINT=0xff99f5bf, SOFT=0xffedf1ee, WARN=0xff9b3425;
    final Handler clock=new Handler(Looper.getMainLooper());
    LinearLayout content,devices,info,summary;
    TextView status,headline,subline,ssid,password,endpoint,amount,guideTitle,guide,capacity,error;
    Button start,reveal,settings;
    RadioGlyph icon;
    String rendered="",lastWifi="";
    boolean showPass=false,requesting=false;
    final Map<String,TextView> counters=new LinkedHashMap<>();
    final Runnable refresh=new Runnable(){public void run(){render();clock.postDelayed(this,800);}};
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
        LinearLayout v=row(parent,true,top);v.setBackground(bg(color,22));v.setPadding(dp(18),dp(17),dp(18),dp(17));return v;
    }
    TextView text(LinearLayout parent,String value,int size,int color,boolean heavy,int top){
        TextView t=new TextView(this);t.setText(value);t.setTextSize(size);t.setTextColor(color);
        t.setIncludeFontPadding(false);t.setLineSpacing(dp(2),1);
        t.setTypeface(Typeface.create(heavy?"sans-serif-medium":"sans-serif",heavy?Typeface.BOLD:Typeface.NORMAL));
        boolean hor=parent.getOrientation()==LinearLayout.HORIZONTAL;
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(hor?0:-1,-2,hor?1:0);
        p.topMargin=dp(top);parent.addView(t,p);return t;
    }
    Button button(LinearLayout parent,String name,int fill,int color,View.OnClickListener action){
        Button b=new Button(this);b.setAllCaps(false);b.setText(name);b.setTextSize(15);
        b.setTextColor(color);b.setTypeface(Typeface.create("sans-serif-medium",Typeface.NORMAL));
        b.setOnClickListener(action);b.setBackground(bg(fill,14));b.setElevation(0);b.setStateListAnimator(null);
        b.setPadding(dp(14),dp(9),dp(14),dp(9));b.setMinWidth(dp(52));b.setMinimumWidth(dp(52));
        boolean full=parent.getOrientation()==LinearLayout.VERTICAL;
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(full?-1:-2,-2);
        if(full)p.topMargin=dp(14);else p.leftMargin=dp(8);
        b.setMinimumHeight(dp(full?53:48));b.setMinHeight(dp(full?53:48));parent.addView(b,p);return b;
    }
    @Override protected void onCreate(Bundle saved){
        super.onCreate(saved);
        getWindow().setDecorFitsSystemWindows(false);
        ScrollView scroll=new ScrollView(this);scroll.setFillViewport(true);scroll.setBackgroundColor(PAPER);
        scroll.setOnApplyWindowInsetsListener((v,ins)->{
            Insets pad=ins.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout());
            v.setPadding(pad.left,pad.top,pad.right,pad.bottom);return ins;
        });
        FrameLayout wrap=new FrameLayout(this);scroll.addView(wrap,new ScrollView.LayoutParams(-1,-2));
        content=new LinearLayout(this);content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(dp(18),dp(20),dp(18),dp(28));
        wrap.addView(content,new FrameLayout.LayoutParams(-1,-2,Gravity.CENTER_HORIZONTAL));
        wrap.addOnLayoutChangeListener((v,l,t,r,b,ol,ot,or,ob)->{
            int w=Math.min(r-l,dp(600));if(w>0&&content.getLayoutParams().width!=w){
                FrameLayout.LayoutParams p=(FrameLayout.LayoutParams)content.getLayoutParams();p.width=w;content.setLayoutParams(p);
            }
        });
        LinearLayout head=row(content,false,0);
        text(head,"zRelay",27,INK,true,0);
        TextView brand=text(head,"2lab.ai",15,FADE,true,0);brand.setGravity(Gravity.END);
        LinearLayout hero=block(content,INK,19);
        LinearLayout h=row(hero,false,0);
        status=text(h,"",14,MINT,true,0);
        icon=new RadioGlyph();h.addView(icon,new LinearLayout.LayoutParams(dp(54),dp(38)));
        headline=text(hero,"",25,WHITE,true,9);
        subline=text(hero,"",14,0xffd6e0da,false,8);
        start=button(hero,"Wi-Fi 열기",MINT,INK,v->toggle());
        error=text(content,"",14,WARN,false,13);
        error.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        settings=button(content,"앱 권한 설정",SOFT,INK,v->startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+getPackageName()))));
        info=block(content,WHITE,12);
        text(info,"Wi-Fi 이름",13,FADE,false,0);ssid=text(info,"",17,INK,true,4);ssid.setTextIsSelectable(true);
        LinearLayout passrow=row(info,false,12);LinearLayout left=new LinearLayout(this);left.setOrientation(LinearLayout.VERTICAL);
        passrow.addView(left,new LinearLayout.LayoutParams(0,-2,1));
        text(left,"암호",13,FADE,false,0);
        password=text(left,"",17,INK,false,4);password.setTypeface(Typeface.MONOSPACE);
        reveal=button(passrow,"보기",SOFT,GREEN,v->{showPass=!showPass;render();});
        text(info,"노트북 접속 주소",13,FADE,false,14);
        endpoint=text(info,"",17,INK,true,4);endpoint.setTextIsSelectable(true);
        summary=row(content,true,18);LinearLayout line=row(summary,false,0);
        text(line,"기기 승인",18,INK,true,0);
        capacity=text(line,"0 / 2",14,GREEN,true,0);capacity.setGravity(Gravity.END);
        devices=row(summary,true,0);amount=text(summary,"",13,FADE,false,8);
        LinearLayout setup=block(content,WHITE,15);
        guideTitle=text(setup,"연결 방법",17,INK,true,0);
        guide=text(setup,"",14,FADE,false,12);guide.setLineSpacing(dp(4),1);
        button(setup,"노트북 설정 보기",SOFT,INK,v->instructions());
        TextView tiny=text(content,"승인은 이 Wi-Fi 세션의 IP 주소에만 적용되며 15분 동안 통신이 없으면 만료됩니다. 이동통신사 공유 한도가 적용될 수 있어요.",12,FADE,false,16);
        tiny.setLineSpacing(dp(3),1);
        setContentView(scroll);
    }
    void instructions(){
        RelayService s=RelayService.running;
        String host=s==null||s.address.isEmpty()?"앱에 표시된 IP":s.address;
        String tip="Wi-Fi에 연결한 뒤 브라우저에서 http://"+host+":8787/ 을 열고 휴대전화에서 본인 주소만 승인하세요.\n\n"+
                "Mac\n시스템 설정 → 네트워크 → Wi-Fi 세부사항 → 프록시에서 웹 프록시(HTTP)와 보안 웹 프록시(HTTPS)를 켭니다. 둘 다 서버는 "+host+", 포트는 8787입니다.\n\n"+
                "Windows\n설정 → 네트워크 및 인터넷 → 프록시 → 수동 설정에서 주소 "+host+"와 포트 8787을 입력하세요.\n\n"+
                "연결을 마치면 프록시 설정을 원래대로 되돌리세요. 이 설정을 무시하는 앱과 UDP는 지원하지 않습니다.";
        new AlertDialog.Builder(this).setTitle("노트북 프록시 설정").setMessage(tip).setPositiveButton("확인",null).show();
    }
    void toggle(){
        RelayService r=RelayService.running;
        if(r!=null){r.finish("");render();return;}
        if(requesting)return;
        String required=Build.VERSION.SDK_INT>=33?Manifest.permission.NEARBY_WIFI_DEVICES:Manifest.permission.ACCESS_FINE_LOCATION;
        if(checkSelfPermission(required)!=PackageManager.PERMISSION_GRANTED){
            requesting=true;
            if(Build.VERSION.SDK_INT>=33)requestPermissions(new String[]{required,Manifest.permission.POST_NOTIFICATIONS},8);
            else requestPermissions(new String[]{Manifest.permission.ACCESS_COARSE_LOCATION,required},8);
        }else launch();
    }
    void launch(){
        try{
            RelayService.lastError="";
            startForegroundService(new Intent(this,RelayService.class).setAction(RelayService.START));
            start.setEnabled(false);clock.postDelayed(()->{start.setEnabled(true);render();},750);
        }catch(RuntimeException ex){
            RelayService.lastError="서비스를 시작하지 못했어요. 앱을 연 상태에서 권한을 확인하세요.";render();
        }
    }
    @Override public void onRequestPermissionsResult(int code,String[] names,int[] grants){
        super.onRequestPermissionsResult(code,names,grants);requesting=false;
        if(code!=8)return;
        String required=Build.VERSION.SDK_INT>=33?Manifest.permission.NEARBY_WIFI_DEVICES:Manifest.permission.ACCESS_FINE_LOCATION;
        if(checkSelfPermission(required)==PackageManager.PERMISSION_GRANTED)launch();
        else{RelayService.lastError=Build.VERSION.SDK_INT>=33?"Wi-Fi를 열려면 주변 기기 권한을 허용하세요.":"Android 11·12에서 Wi-Fi를 열려면 정확한 위치 권한과 위치 서비스가 필요합니다.";render();}
    }
    @Override protected void onResume(){super.onResume();clock.removeCallbacks(refresh);refresh.run();}
    @Override protected void onPause(){clock.removeCallbacks(refresh);showPass=false;password.setText("••••••••");super.onPause();}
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
        if (showPass&&(getWindow().getAttributes().flags & WindowManager.LayoutParams.FLAG_SECURE)==0) getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        else if (!showPass&&(getWindow().getAttributes().flags & WindowManager.LayoutParams.FLAG_SECURE)!=0) getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        error.setVisibility(failed?View.VISIBLE:View.GONE);set(error,RelayService.lastError);
        settings.setVisibility(failed&&RelayService.lastError.contains("권한")?View.VISIBLE:View.GONE);
        set(status,on?(ready?"●  공유 중":"◌  준비 중"):"○  꺼짐");
        set(headline,on?(ready?"전용 Wi-Fi 연결 가능":r.message):"내 노트북에 연결하기");
        set(subline,!on?"내가 승인한 노트북 두 대까지 웹 연결을 공유합니다.":!ready?"주소가 나타날 때까지 잠시 기다려 주세요.":r.online()?"휴대전화 인터넷 연결 확인됨":"휴대전화의 인터넷 연결을 확인하세요.");
        set(start,!on?"Wi-Fi 열기":ready?"공유 종료":"취소");
        info.setVisibility(ready?View.VISIBLE:View.GONE);summary.setVisibility(ready?View.VISIBLE:View.GONE);
        set(guideTitle,ready?"노트북에서 할 일":"시작 전 확인");
        set(guide,ready?
                "1   위 Wi-Fi에 연결하고 ‘인터넷 없음’이 표시되어도 연결을 유지하세요.\n\n2   브라우저에서 위 접속 주소를 열고 휴대전화에서 기기를 승인하세요.\n\n3   HTTP와 HTTPS 프록시 주소를 "+r.address+", 포트를 8787로 설정하세요.":
                "1   모바일 데이터를 켜고 기본 모바일 핫스팟을 끄세요. 기존 연결은 끊어집니다.\n\n2   Wi-Fi를 열고 표시된 이름과 암호로 노트북을 연결하세요.\n\n3   휴대전화에서 기기를 승인한 뒤 노트북의 웹 프록시를 설정하세요.");
        if(!ready){
            rendered="";counters.clear();devices.removeAllViews();ssid.setText("");password.setText("");endpoint.setText("");return;
        }
        set(ssid,r.ssid);set(password,showPass?r.pass:"••••••••");set(reveal,showPass?"숨기기":"보기");
        set(endpoint,"http://"+r.address+":8787/");
        List<NetworkPolicy.Client> list=r.clients();
        StringBuilder key=new StringBuilder("live");int count=0;long total=0;
        for(NetworkPolicy.Client c:list){key.append(c.ip).append('/').append(c.state);if(c.state==NetworkPolicy.ALLOWED)count++;total+=c.rx+c.tx;}
        set(capacity,count+" / 2 승인");set(amount,"이번 세션 중계량   "+size(total));
        if(!rendered.equals(key.toString())){
            rendered=key.toString();devices.removeAllViews();counters.clear();
            if(list.isEmpty())text(devices,"노트북에서 접속 주소를 열면 여기에 표시됩니다.",14,FADE,false,9);
            for(NetworkPolicy.Client c:list){
                LinearLayout card=block(devices,WHITE,10);
                text(card,c.ip,17,INK,true,0);
                counters.put(c.ip,text(card,"",13,FADE,false,4));
                LinearLayout actions=row(card,false,9);
                boolean ok=c.state==NetworkPolicy.ALLOWED,blocked=c.state==NetworkPolicy.DENIED;
                text(actions,ok?"승인됨":blocked?"차단됨":"승인 대기",14,ok?GREEN:blocked?WARN:INK,true,0);
                if(!blocked)button(actions,"차단",SOFT,WARN,v->change(r,c.ip,false));
                if(!ok)button(actions,"승인",INK,WHITE,v->change(r,c.ip,true));
            }
        }
        for(NetworkPolicy.Client c:list)set(counters.get(c.ip),"받음 "+size(c.rx)+"    보냄 "+size(c.tx));
    }
    void change(RelayService source,String ip,boolean approve){
        if(source!=RelayService.running||!source.authorize(ip,approve))
            Toast.makeText(this,"현재 대기 목록과 승인 한도 두 대를 확인하세요.",Toast.LENGTH_SHORT).show();
        render();
    }
    private final class RadioGlyph extends View{
        final Paint ink=new Paint(Paint.ANTI_ALIAS_FLAG);
        RadioGlyph(){super(MainActivity.this);}
        @Override protected void onDraw(Canvas canvas){
            float x=getWidth()*.5f,y=getHeight()-dp(5);
            ink.setColor(MINT);ink.setStyle(Paint.Style.STROKE);ink.setStrokeCap(Paint.Cap.ROUND);ink.setStrokeWidth(dp(3));
            for(int i=0;i<3;i++){float r=dp(11+10*i);canvas.drawArc(x-r,y-r,x+r,y+r,225,90,false,ink);}
            ink.setStyle(Paint.Style.FILL);canvas.drawCircle(x,y,dp(3),ink);
        }
    }
}
