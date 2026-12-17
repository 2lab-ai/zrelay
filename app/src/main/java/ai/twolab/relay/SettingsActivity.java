package ai.twolab.relay;

import android.app.AlertDialog;
import android.content.Intent;
import android.graphics.Typeface;
import android.os.Bundle;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.inputmethod.EditorInfo;
import android.widget.*;
import java.io.IOException;
import java.security.GeneralSecurityException;

/** Edits a draft. Only the explicit save action changes the next reservation. */
public final class SettingsActivity extends RelayScreen {
    private EditText port, idle, stop, budget, name, pass;
    private Switch discovery, page, http, https;
    private RadioGroup language;
    private boolean adjusting;

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        text(head,tr("Settings","설정"),25,INK,true,0);
        button(head,tr("Cancel","취소"),SOFT,INK,v->finish());
        button(head,tr("Save","저장"),INK,MINT,v->save());
        text(content, RelayService.running==null ?
                tr("Connection settings apply the next time you start Wi-Fi.","저장한 설정은 Wi-Fi를 열 때 적용됩니다.") :
                tr("This session stays connected. Changes to the connection apply next time.","지금 연결은 유지됩니다. 변경 사항은 다음에 Wi-Fi를 열 때 적용됩니다."),
                14,GREEN,false,4);

        LinearLayout app=card(tr("Language","언어"));
        language=new RadioGroup(this);
        language.setOrientation(RadioGroup.HORIZONTAL);
        app.addView(language,new LinearLayout.LayoutParams(-1,-2));
        for(int id=12;id<=13;id++){
            RadioButton choice=new RadioButton(this);
            choice.setId(id);
            choice.setText(id==12?"English":"한국어");
            choice.setTextColor(INK);
            choice.setTextSize(15);
            choice.setMinHeight(dp(48));
            language.addView(choice,new RadioGroup.LayoutParams(0,-2,1));
        }
        button(app,tr("Our manifesto","사용자 권리 선언"),SOFT,GREEN,
                v->startActivity(new Intent(this,ManifestoActivity.class)));
        LinearLayout auto=card(tr("Automatic setup","자동 연결"));
        discovery=option(auto,tr("Set up the laptop proxy","노트북에서 자동 설정"),1);
        page=option(auto,tr("Open the setup page","연결 안내 자동 열기"),2);
        discovery.setOnCheckedChangeListener((v,enabled)->{
            page.setEnabled(enabled);
            page.setAlpha(enabled?1f:0.45f);
        });
        text(auto,tr("Run zRelay Connect on the laptop. Enter the phone code once to set up a separate browser window.","노트북에서 zRelay Connect를 실행하면 별도 브라우저 창에 프록시를 설정합니다. 첫 연결 때 휴대전화 코드를 입력하세요."),13,FADE,false,5);

        LinearLayout network=card(tr("Proxy","프록시"));
        port=number(network,tr("Port","포트"),tr("1024–65535 except 48787","1024~65535 · 48787 제외"),3);
        http=option(network,"HTTP  ·  80",4);
        https=option(network,"HTTPS  ·  443",5);
        http.setOnCheckedChangeListener((v,on)->allowOne(http,https,on));
        https.setOnCheckedChangeListener((v,on)->allowOne(https,http,on));

        LinearLayout traffic=card(tr("Data limit","데이터 한도"));
        budget=number(traffic,tr("Session limit","한 번에 공유할 양"),tr("0–999999 MB · 0 for no limit","0~999999 MB · 0은 제한 없음"),11);
        text(traffic,tr("Traffic pauses when all uploads and downloads reach this limit. Starting Wi-Fi resets the counter. Your carrier may count data differently.","모든 기기의 송수신량을 더해 한도에 도달하면 중계를 멈춥니다. Wi-Fi를 다시 열면 0부터 셉니다. 통신사 집계와 다를 수 있어요."),13,FADE,false,9);
        LinearLayout access=card(tr("Devices and timers","기기와 시간"));
        idle=number(access,tr("Idle timeout","미사용 시 승인 만료"),tr("1–1440 minutes","1~1440분"),7);
        stop=number(access,tr("Stop sharing after","공유 자동 종료"),tr("0–1440 min · 0 disables timer","0~1440분 · 0은 계속 공유"),8);
        text(access,tr("Approvals apply to IP addresses for this session only.","기기 승인은 이 Wi-Fi 세션의 IP에만 적용됩니다."),13,FADE,false,9);

        LinearLayout wifi=card(tr("Private Wi-Fi","전용 Wi-Fi"));
        if(RelaySettings.customWifiSupported()){
            text(wifi,tr("Leave both fields blank to let Android generate the name and password. To use your own, enter printable ASCII characters.","두 칸을 비우면 Android가 매번 이름과 암호를 정합니다. 직접 정할 때는 영문, 숫자, 기호를 사용하세요."),13,FADE,false,7);
            name=stringField(wifi,tr("Wi-Fi name","Wi-Fi 이름"),tr("1–32 characters","1~32자"),false,9);
            pass=stringField(wifi,tr("Password","암호"),tr("8–63 characters","8~63자"),true,10);
            text(wifi,tr("Your password is encrypted on this phone.","입력한 암호는 휴대전화에 암호화해 저장합니다."),13,FADE,false,8);
        }else{
            text(wifi,tr("Android chooses the name and password on this device. Custom Wi-Fi credentials require Android 17 or later.","이 기기에서는 Android가 Wi-Fi 이름과 암호를 정합니다. 직접 지정하려면 Android 17 이상이 필요합니다."),14,FADE,false,8);
        }
        button(content,tr("Restore defaults","기본값으로 돌리기"),SOFT,GREEN,v->
                new AlertDialog.Builder(this).setTitle(tr("Restore defaults?","기본값을 불러올까요?"))
                        .setMessage(tr("This also clears the Wi-Fi name and password. Tap Save to apply the defaults.","입력한 Wi-Fi 이름과 암호도 지워집니다. 저장을 눌러야 적용됩니다."))
                        .setNegativeButton(tr("Cancel","취소"),null)
                        .setPositiveButton(tr("Restore","기본값 불러오기"),(dialog,which)->{
                            populate(RelaySettings.DEFAULT);
                            show(tr("Defaults loaded. Tap Save to apply.","기본값을 불러왔어요. 적용하려면 저장을 누르세요."));
                        }).show());
        content.setFocusableInTouchMode(true);
        content.requestFocus();
        populate(RelaySettings.load(this));
    }

    private LinearLayout card(String title){
        LinearLayout box=block(content,WHITE,14);
        text(box,title,17,INK,true,0);
        return box;
    }

    private Switch option(LinearLayout box, String title, int id){
        Switch toggle=new Switch(this);
        toggle.setId(id);
        toggle.setText(title);
        toggle.setTextSize(15);
        toggle.setTextColor(INK);
        toggle.setSwitchPadding(dp(10));
        toggle.setMinHeight(dp(48));
        toggle.setGravity(Gravity.CENTER_VERTICAL);
        box.addView(toggle,new LinearLayout.LayoutParams(-1,-2));
        return toggle;
    }

    private EditText field(int id, int type, String label){
        EditText edit=new EditText(this);
        edit.setId(id);
        edit.setSingleLine();
        edit.setInputType(type);
        edit.setContentDescription(label);
        edit.setTextSize(16);
        edit.setTextColor(INK);
        edit.setHintTextColor(FADE);
        edit.setBackground(bg(SOFT,12));
        edit.setPadding(dp(12),dp(7),dp(12),dp(7));
        edit.setMinHeight(dp(48));
        edit.setTypeface(Typeface.MONOSPACE);
        edit.setSelectAllOnFocus(true);
        edit.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        edit.setImeOptions(EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING);
        return edit;
    }

    private EditText number(LinearLayout box,String label,String hint,int id){
        LinearLayout line=row(box,false,10);
        LinearLayout left=new LinearLayout(this);
        left.setOrientation(LinearLayout.VERTICAL);
        line.addView(left,new LinearLayout.LayoutParams(0,-2,1));
        TextView title=text(left,label,15,INK,false,0);
        title.setLabelFor(id);
        text(left,hint,12,FADE,false,4);
        EditText edit=field(id,InputType.TYPE_CLASS_NUMBER,label);
        edit.setGravity(Gravity.END|Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(dp(92),-2);
        p.leftMargin=dp(5);
        line.addView(edit,p);
        return edit;
    }

    private EditText stringField(LinearLayout box,String label,String hint,boolean secret,int id){
        TextView title=text(box,label,14,INK,true,12);
        title.setLabelFor(id);
        int type=InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS |
                (secret?InputType.TYPE_TEXT_VARIATION_PASSWORD:InputType.TYPE_TEXT_VARIATION_NORMAL);
        EditText edit=field(id,type,label);
        edit.setHint(hint);
        // Keep Wi-Fi credentials out of Android saved instance state.
        edit.setSaveEnabled(false);
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(-1,-2);
        p.topMargin=dp(5);
        box.addView(edit,p);
        return edit;
    }

    private void populate(RelaySettings s){
        adjusting=true;
        language.check(s.korean?13:12);
        discovery.setChecked(s.discovery);
        page.setEnabled(s.discovery);
        page.setAlpha(s.discovery?1f:0.45f);
        page.setChecked(s.openPage);
        port.setText(String.valueOf(s.port));
        http.setChecked(s.http);
        https.setChecked(s.https);
        budget.setText(String.valueOf(s.budgetMB));
        idle.setText(String.valueOf(s.idleMinutes));
        stop.setText(String.valueOf(s.stopMinutes));
        if(name!=null){
            name.setText(s.ssid);
            pass.setText(s.passphrase);
        }
        adjusting=false;
    }

    private void allowOne(Switch toggled,Switch other,boolean enabled){
        if(!adjusting&&!enabled&&!other.isChecked()){
            toggled.setChecked(true);
            show(tr("Keep HTTP or HTTPS enabled.","HTTP와 HTTPS 중 하나 이상을 켜세요."));
        }
    }

    private void show(String message){
        Toast.makeText(this,message,Toast.LENGTH_LONG).show();
    }

    private void fail(EditText field,String message){
        field.requestFocus();
        field.setError(message);
        show(message);
    }

    private int read(EditText field,int low,int high,String label){
        try{
            int n=Integer.parseInt(field.getText().toString());
            if(n>=low&&n<=high)return n;
        }catch(NumberFormatException ignored){}
        fail(field,tr(label+" must be between "+low+" and "+high+".",label+" 범위는 "+low+"~"+high+"입니다."));
        return -1;
    }

    private void save(){
        int p=read(port,1024,65535,tr("Port","포트"));
        if(p<0)return;
        if(p==RelaySettings.DISCOVERY_PORT){fail(port,tr("Port 48787 is reserved for discovery.","48787은 자동 연결 전용 포트입니다."));return;}
        int cap=read(budget,0,999999,tr("Data limit (MB)","데이터 한도(MB)"));
        if(cap<0)return;
        int timeout=read(idle,1,1440,tr("Idle timeout (minutes)","미사용 시간(분)"));
        if(timeout<0)return;
        int duration=read(stop,0,1440,tr("Stop timer (minutes)","자동 종료 시간(분)"));
        if(duration<0)return;
        String ssid=name==null?"":name.getText().toString();
        String password=pass==null?"":pass.getText().toString();
        if(!RelaySettings.validWifi(ssid,password)){
            if(ssid.trim().isEmpty()||!ssid.matches("[ -~]{1,32}"))
                fail(name,tr("Use 1–32 printable ASCII characters for the name or clear both fields.","이름은 영문·숫자·기호 1~32자로 입력하거나 이름과 암호를 모두 비우세요."));
            else fail(pass,tr("Use 8–63 printable ASCII characters for the password or clear both fields.","암호는 영문·숫자·기호 8~63자로 입력하거나 이름과 암호를 모두 비우세요."));
            return;
        }
        if(!http.isChecked()&&!https.isChecked()){show(tr("Keep HTTP or HTTPS enabled.","HTTP와 HTTPS 중 하나 이상을 켜세요."));return;}
        RelaySettings draft=new RelaySettings(p,timeout,duration,cap,discovery.isChecked(),
                page.isChecked(),http.isChecked(),https.isChecked(),language.getCheckedRadioButtonId()==13,ssid,password);
        try{
            draft.save(this);
            korean=draft.korean;
            show(RelayService.running==null?tr("Settings saved.","설정을 저장했어요."):
                    tr("Connection changes apply next session.","연결 설정은 다음에 Wi-Fi를 열 때 적용됩니다."));
            finish();
        }catch(GeneralSecurityException | IOException | RuntimeException e){
            show(tr("Could not save. Try clearing both Wi-Fi fields and save again.","설정을 저장하지 못했어요. Wi-Fi 이름과 암호를 비워서 다시 시도하세요."));
        }
    }
}
