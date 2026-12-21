package ai.twolab.relay;

import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Intent;
import android.content.ActivityNotFoundException;
import android.net.Uri;
import android.os.Build;
import android.os.PowerManager;
import android.os.PersistableBundle;
import android.provider.Settings;
import android.view.WindowManager;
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
    private EditText port, idle, stop, budget, name, pass, maxSessions;
    private Switch discovery, page, http, https, keepAwake, randomWifi, splice, extended;
    private TextView batteryStatus;
    private Button saveButton, cancelButton;
    private String savedName="";
    private RadioGroup language;
    private boolean adjusting;
    private Thread comparison;

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        text(head,tr("Settings","설정"),25,ink,true,0);
        cancelButton=button(head,tr("Cancel","취소"),soft,ink,v->finish());
        saveButton=button(head,tr("Save","저장"),ink,surface,v->save());
        text(content, RelayService.running==null ?
                tr("Connection settings apply the next time you start Wi-Fi.","저장한 설정은 Wi-Fi를 열 때 적용됩니다.") :
                tr("This session stays connected. Changes to the connection apply next time.","지금 연결은 유지됩니다. 변경 사항은 다음에 Wi-Fi를 열 때 적용됩니다."),
                14,ink,false,4);

        LinearLayout app=card(tr("Language","언어"));
        language=new RadioGroup(this);
        language.setOrientation(RadioGroup.HORIZONTAL);
        app.addView(language,new LinearLayout.LayoutParams(-1,-2));
        for(int id=12;id<=13;id++){
            RadioButton choice=new RadioButton(this);
            choice.setId(id);
            choice.setText(id==12?"English":"한국어");
            choice.setTextColor(ink);
            choice.setTextSize(15);
            choice.setMinHeight(dp(48));
            language.addView(choice,new RadioGroup.LayoutParams(0,-2,1));
        }
        button(app,tr("Privacy policy","개인정보 처리방침"),soft,ink,v->openPrivacy());
        button(app,tr("Our manifesto","사용자 권리 선언"),soft,ink,
                v->startActivity(new Intent(this,ManifestoActivity.class)));
        LinearLayout auto=card(tr("Automatic setup","자동 연결"));
        discovery=option(auto,tr("Auto proxy discovery","프록시 자동 검색"),1);
        page=option(auto,tr("Open the setup page","연결 안내 자동 열기"),2);
        discovery.setOnCheckedChangeListener((v,enabled)->{
            page.setEnabled(enabled);
            page.setAlpha(enabled?1f:0.45f);
        });
        text(auto,tr("Connect finds this phone by its public key on the private Wi-Fi. With TCP, UDP and ping enabled, Connect requests administrator access to route all apps. Otherwise it opens a separate browser.",
                "전용 Wi-Fi에 앱의 공개 키를 보내 Connect가 이 휴대전화를 찾습니다. ‘TCP·UDP와 ping’도 켜면 노트북에서 관리자 권한을 요청해 모든 앱을 연결합니다. 이 옵션을 끄면 별도 브라우저 창을 엽니다."),13,muted,false,5);
        text(auto,tr("For networks configured for WPAD, zRelay serves /wpad.dat on port 80 when available. If your laptop cannot find it, use Connect or enter the PAC URL.",
                "WPAD를 지원하도록 설정한 네트워크에서는 80번 포트를 사용할 수 있을 때 /wpad.dat를 제공합니다. 노트북이 찾지 못하면 Connect를 쓰거나 PAC 주소를 입력하세요."),13,muted,false,8);

        LinearLayout power=card(tr("Screen lock","화면 잠금"));
        keepAwake=option(power,tr("Keep sharing when locked","잠금 상태에서 공유 유지"),14);
        text(power,tr("Keeps traffic moving with the screen off. Uses extra battery only while sharing. Android may still limit background activity.",
                "화면이 꺼져도 통신을 계속 처리합니다. 공유 중에만 배터리를 더 사용합니다. 기기의 절전 설정에 따라 연결이 제한될 수 있어요."),13,muted,false,5);
        text(power,tr("Swiping away the app leaves sharing on. Use Stop sharing in the app or notification. Android can recover saved Wi-Fi while this option is on and no budget or stop timer applies. Recovery requires fresh approvals.",
                "최근 앱에서 닫아도 공유는 유지됩니다. 앱이나 알림의 ‘공유 종료’로 끄세요. 이 옵션을 켜고 용량 한도와 자동 종료를 설정하지 않은 경우 Android가 고정 Wi-Fi를 복구할 수 있어요. 복구 후 기기를 다시 승인해야 합니다."),13,muted,false,8);
        batteryStatus=text(power,"",13,ink,true,12);
        text(power,tr("If sharing stops after lock, check the event times below. Low Power Standby can suspend network access when the screen is off. For battery optimization, choose Unrestricted for zRelay if available.",
                "잠금 뒤 끊기면 연결 기록의 시각을 확인하세요. 저전력 대기 중에는 네트워크가 제한될 수 있어요. 배터리 설정에서 zRelay를 ‘제한 없음’ 또는 ‘최적화 안 함’으로 지정할 수 있어요."),13,muted,false,7);
        button(power,tr("Connection history","연결 기록"),soft,ink,v->history((Button)v));
        button(power,tr("Battery settings","배터리 설정 열기"),soft,ink,v->batterySettings());
        button(power,tr("Allow battery exemption","배터리 최적화 예외 요청"),soft,ink,v->batteryExemption());
        if ("samsung".equalsIgnoreCase(Build.MANUFACTURER)) {
            button(power,tr("Never sleeping apps","절전 예외 앱 열기"),soft,ink,v->galaxySettings());
            text(power,tr("On Galaxy, add zRelay to Never sleeping apps if available. This may use more battery.",
                    "갤럭시에서는 ‘절전 예외 앱’에 zRelay를 추가해 보세요. 배터리 소모가 늘 수 있어요."),13,muted,false,7);
        }
        LinearLayout network=card(tr("Proxy","프록시"));
        port=number(network,tr("Port","포트"),tr("1024–65535 except 48787","1024~65535 · 48787 제외"),3);
        String range=LocalProxy.MIN_SESSIONS+"–"+LocalProxy.MAX_SESSIONS;
        maxSessions=number(network,tr("Concurrent TCP and UDP connections","동시 TCP·UDP 연결"),
                tr(range+" across all devices",range+" · 모든 기기 합계"),16);
        text(network,tr("All apps shares this limit across devices. Direct connections are capped at 192. Your phone may support fewer.",
                "모든 앱 모드에서는 전 기기가 이 한도를 공유합니다. 직접 연결은 최대 192개이며, 휴대전화에 따라 실제 연결 수가 더 적을 수 있습니다."),13,muted,false,5);
        http=option(network,"HTTP  ·  80",4);
        https=option(network,"HTTPS  ·  443",5);
        text(network,tr("Approved guests can use the web protocols selected here. Both are on by default. Plain HTTP can expose addresses, passwords and page contents. Turn it off for HTTPS only.",
                "게스트 IP를 승인하면 여기서 선택한 웹 프로토콜만 허용됩니다. 기본적으로 두 가지 모두 켜져 있습니다. 일반 HTTP는 주소와 비밀번호, 페이지 내용이 노출될 수 있습니다. HTTPS만 허용하려면 HTTP를 끄세요."),13,muted,false,6);
        http.setOnCheckedChangeListener((v,on)->allowOne(http,https,on));
        https.setOnCheckedChangeListener((v,on)->allowOne(https,http,on));
        extended=option(network,tr("TCP, UDP and ping","TCP·UDP와 ping"),18);
        text(network,tr("Match the Connect or Mac code and IP before approving the signed request. With discovery off, approve the laptop’s manual connection separately. This allows ping (ICMP Echo) and TCP and UDP ports 1–65535 on public hosts, including 80 and 443 regardless of web settings. Use encrypted connections.",
                "Connect 또는 Mac 기기 코드와 IP를 대조한 뒤 서명된 요청을 승인하세요. 자동 검색을 끈 경우에는 노트북의 수동 연결을 별도로 승인하세요. 공인 주소로 ping(ICMP Echo)과 TCP·UDP 1~65535번 포트를 허용합니다. 웹 설정과 관계없이 80번과 443번도 포함됩니다. 암호화된 연결을 사용하세요."),13,muted,false,6);
        splice=option(network,tr("Kernel relay (splice)","커널 중계(splice)"),17);
        text(network,tr("Reduces copying during large transfers. zRelay uses the standard relay if you turn this off, set a session limit or use an unsupported device.",
                "대용량 전송 시 데이터 복사를 줄입니다. 이 옵션을 끄거나 공유 한도를 설정하면 기본 방식으로 중계합니다. 미지원 기기에서도 기본 방식을 사용합니다."),13,muted,false,5);

        Button compare=button(network,tr("Compare on this phone","이 휴대폰에서 속도 비교"),soft,ink,v->{});
        TextView result=text(network,tr("Local test only. No mobile data used.",
                "휴대폰 내부에서만 측정합니다. 모바일 데이터를 쓰지 않아요."),13,muted,false,6);
        result.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        compare.setOnClickListener(v->comparePaths(compare,result));

        LinearLayout traffic=card(tr("Data limit","데이터 한도"));
        budget=number(traffic,tr("Session limit","한 번에 공유할 양"),tr("0–999999 MB · 0 for no limit","0~999999 MB · 0은 제한 없음"),11);
        text(traffic,tr("Traffic pauses when all uploads and downloads reach this limit. Starting Wi-Fi resets the counter. Your carrier may count data differently.","모든 기기의 송수신량을 더해 한도에 도달하면 중계를 멈춥니다. Wi-Fi를 다시 열면 0부터 셉니다. 통신사 집계와 다를 수 있어요."),13,muted,false,9);
        LinearLayout access=card(tr("Devices and timers","기기와 시간"));
        idle=number(access,tr("Idle timeout","미사용 시 승인 만료"),tr("0–1440 min · 0 keeps approvals","0~1440분 · 0은 만료 없음"),7);
        stop=number(access,tr("Stop sharing after","공유 자동 종료"),tr("0–1440 min · 0 disables timer","0~1440분 · 0은 계속 공유"),8);
        text(access,tr("Approvals follow IP addresses for this session. Use a timeout if devices change. A new device could receive an approved address.","승인은 이번 공유의 IP에 적용됩니다. 다른 기기가 승인된 IP를 배정받을 수 있어요. 기기가 자주 바뀌면 만료 시간을 설정하세요."),13,muted,false,9);

        LinearLayout wifi=card(tr("Private Wi-Fi","전용 Wi-Fi"));
        randomWifi=option(wifi,tr("Use temporary Android hotspot","Android 임시 핫스팟 사용"),15);
        text(wifi,tr("Use this if Wi-Fi Direct is unavailable. Android chooses a temporary name and password for each session. Saved credentials are kept.",
                "Wi-Fi Direct를 쓸 수 없을 때만 켜세요. 매번 임시 이름과 암호를 사용하며 저장된 정보는 유지됩니다."),13,muted,false,7);
        LinearLayout savedWifi=row(wifi,true,4);
        randomWifi.setOnCheckedChangeListener((v,on)->savedWifi.setVisibility(on?View.GONE:View.VISIBLE));
        {
            savedName=RelaySettings.storedName(this);
            text(savedWifi,savedName.isEmpty()?tr("Your first session creates a saved name and password. Leave both fields empty to use them, or set your own now.",
                    "처음 Wi-Fi를 열 때 이름과 암호가 생성됩니다. 두 칸을 비워 자동으로 만들거나 직접 지정하세요."):
                    tr("zRelay reuses this Wi-Fi name and password. Leave the password blank to keep it.",
                    "Wi-Fi를 다시 열어도 이름과 암호가 유지됩니다. 암호를 그대로 쓰려면 암호 칸을 비워 두세요."),13,muted,false,7);
            name=stringField(savedWifi,tr("Wi-Fi name","Wi-Fi 이름"),tr("1–32 characters","1~32자"),false,9);
            pass=stringField(savedWifi,tr("Password","암호"),savedName.isEmpty()?tr("8–63 characters","8~63자"):
                    tr("Saved · encrypted","저장됨 · 암호화"),true,10);
            pass.setOnFocusChangeListener((v,focus)->{
                if(focus)getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
            });
            name.setText(savedName);
            button(savedWifi,tr("New password","새 암호 만들기"),soft,ink,v->
                new AlertDialog.Builder(this).setTitle(tr("Generate a new password?","새 암호를 만들까요?"))
                    .setMessage(tr("Tap Save to use it next session. Reconnect your devices with the new password shown on the sharing screen.",
                            "저장하면 다음 공유부터 새 암호가 적용됩니다. 공유 화면에 표시된 새 암호로 기기를 다시 연결하세요."))
                    .setNegativeButton(tr("Cancel","취소"),null)
                    .setPositiveButton(tr("Generate","만들기"),(dialog,which)->{
                        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
                        if(name.getText().toString().trim().isEmpty())
                            name.setText(savedName.isEmpty()?WifiProfile.newName():savedName);
                        pass.setText(WifiProfile.newPassword());
                        show(tr("New password generated. Tap Save to use it.","새 암호를 만들었어요. 적용하려면 저장을 누르세요."));
                    }).show());
            text(savedWifi,tr("Passwords are encrypted on this phone. Tap Show while sharing to view the current password.",
                    "암호는 휴대전화에 암호화해 저장합니다. 현재 암호는 공유 중에 ‘보기’를 누르면 확인할 수 있습니다."),13,muted,false,8);
            text(savedWifi,tr("Wi-Fi Direct adds DIRECT-zR- if the name lacks a DIRECT-XX prefix, and may shorten it to 32 characters.",
                    "Wi-Fi Direct에서 DIRECT-XX 형식으로 시작하지 않는 이름에는 DIRECT-zR-이 붙고 32자까지 잘릴 수 있습니다."),13,muted,false,8);
        }
        button(content,tr("Restore defaults","기본값으로 돌리기"),soft,ink,v->
                new AlertDialog.Builder(this).setTitle(tr("Restore defaults?","기본값을 불러올까요?"))
                        .setMessage(tr("Your Wi-Fi name and password stay the same. Tap Save to apply other defaults.","저장한 Wi-Fi 이름과 암호는 유지됩니다. 나머지 기본값은 저장을 눌러야 적용됩니다."))
                        .setNegativeButton(tr("Cancel","취소"),null)
                        .setPositiveButton(tr("Restore","기본값 불러오기"),(dialog,which)->{
                            populate(RelaySettings.DEFAULT);
                            if(name!=null){name.setText(savedName);pass.setText("");}
                            show(tr("Defaults loaded. Tap Save to apply.","기본값을 불러왔어요. 적용하려면 저장을 누르세요."));
                        }).show());
        content.setFocusableInTouchMode(true);
        content.requestFocus();
        populate(RelaySettings.load(this));
    }

    private void comparePaths(Button button, TextView result) {
        if (comparison != null) return;
        button.setEnabled(false);
        result.setText(tr("Comparing local transfers…","내부 전송 속도 비교 중…"));
        comparison = new Thread(() -> {
            String summary;
            try {
                LocalProxy.Kernel kernel = KernelRelay.available();
                if (kernel == null) throw new IOException("Unavailable");
                RelayComparison.Result rates = RelayComparison.run(kernel);
                summary = String.format(java.util.Locale.ROOT, tr(
                        "Local only · MiB/s\nStandard %.1f   /   Kernel %.1f\nChoose a mode above and save. Internet speeds can differ.",
                        "휴대폰 내부 전송 · MiB/s\n일반 %.1f   /   커널 %.1f\n위에서 방식을 고른 뒤 저장하세요. 인터넷 속도는 다를 수 있어요."),
                        rates.standard, rates.splice);
            } catch (Exception | LinkageError failed) {
                summary = tr("Comparison unavailable. The standard relay still works.",
                        "비교를 완료하지 못했어요. 일반 중계는 사용할 수 있습니다.");
            }
            String message = summary;
            runOnUiThread(() -> {
                if (isFinishing() || isDestroyed()) return;
                comparison = null;
                result.setText(message);
                button.setEnabled(true);
            });
        }, "zRelay-compare");
        comparison.start();
    }

    @Override protected void onDestroy() {
        if (comparison != null) comparison.interrupt();
        super.onDestroy();
    }

    @Override protected void onResume(){
        super.onResume();
        SharingHistory.current(this,korean,status->{
            if (!isFinishing() && !isDestroyed()) batteryStatus.setText(status);
        });
    }

    private void history(Button button) {
        button.setEnabled(false);
        SharingHistory.recent(this,korean,rows->{
            if (isFinishing() || isDestroyed()) return;
            button.setEnabled(true);
            if (rows == null) {
                show(tr("Could not read connection history.","연결 기록을 불러올 수 없어요."));
                return;
            }
            AlertDialog.Builder dialog = new AlertDialog.Builder(this)
                    .setTitle(tr("Connection history","연결 기록"))
                    .setPositiveButton(tr("Done","닫기"),null);
            if (rows.isEmpty()) {
                dialog.setMessage(tr("No sharing events saved on this phone.","이 휴대폰에 저장된 연결 기록이 없어요."));
            } else {
                String note=tr("Last 10 events on this phone, newest first. Power settings alone cannot explain a drop. ? means unavailable.",
                        "휴대폰에 저장된 최근 기록을 최대 10개까지 최신순으로 표시해요. 절전 상태만으로 끊김 원인을 단정할 수 없어요. ?는 확인할 수 없는 값이에요.");
                dialog.setMessage(note+"\n\n"+rows)
                        .setNegativeButton(tr("Copy","복사"),(d,w)->copyHistory(rows))
                        .setNeutralButton(tr("Clear","삭제"),(d,w)->clearHistory());
            }
            dialog.show();
        });
    }

    private void copyHistory(String rows) {
        try {
            ClipData clip=ClipData.newPlainText(tr("zRelay connection history","zRelay 연결 기록"),rows);
            if (Build.VERSION.SDK_INT>=33) {
                PersistableBundle extras=new PersistableBundle();
                extras.putBoolean(ClipDescription.EXTRA_IS_SENSITIVE,true);
                clip.getDescription().setExtras(extras);
            }
            getSystemService(ClipboardManager.class).setPrimaryClip(clip);
            if (Build.VERSION.SDK_INT<33) show(tr("History copied.","연결 기록을 복사했어요."));
        } catch (RuntimeException unavailable) {
            show(tr("Could not copy history.","연결 기록을 복사하지 못했어요."));
        }
    }

    private void clearHistory() {
        new AlertDialog.Builder(this).setTitle(tr("Clear all connection history?","연결 기록을 모두 삭제할까요?"))
                .setMessage(tr("Sharing and saved Wi-Fi settings will stay as they are.",
                        "공유 상태와 저장된 Wi-Fi 설정은 유지됩니다."))
                .setNegativeButton(tr("Cancel","취소"),null)
                .setPositiveButton(tr("Clear","삭제"),(d,w)->SharingHistory.clear(this,ok->{
                    if (!isFinishing() && !isDestroyed()) show(ok ? tr("History cleared.","기록을 삭제했어요.")
                            : tr("Could not clear history.","기록을 삭제하지 못했어요."));
                })).show();
    }

    private void galaxySettings() {
        try {
            startActivity(new Intent("com.samsung.android.sm.ACTION_OPEN_CHECKABLE_LISTACTIVITY")
                    .setPackage("com.samsung.android.lool").putExtra("activity_type",2));
        } catch (ActivityNotFoundException | SecurityException unavailable) {
            show(tr("Open Settings → Battery → Background usage limits → Never sleeping apps.",
                    "설정 → 배터리 → 백그라운드 앱 사용 제한 → 절전 예외 앱을 여세요."));
        }
    }

    private void batterySettings(){
        try{
            startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
        }catch(ActivityNotFoundException | SecurityException missing){
            try{
                startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:"+getPackageName())));
            }catch(ActivityNotFoundException | SecurityException unavailable){
                show(tr("Open Settings → Apps → zRelay → Battery.","설정 → 애플리케이션 → zRelay → 배터리를 여세요."));
            }
        }
    }

    private void batteryExemption(){
        if (Build.VERSION.SDK_INT < 23) {
            show(tr("This Android version does not use battery optimization exemptions.",
                    "이 Android 버전은 배터리 최적화 예외를 사용하지 않습니다."));
            return;
        }
        try {
            PowerManager pm=getSystemService(PowerManager.class);
            if (pm != null && pm.isIgnoringBatteryOptimizations(getPackageName())) {
                show(tr("zRelay is already exempt from battery optimization.",
                        "zRelay는 이미 배터리 최적화 예외로 설정되어 있습니다."));
                return;
            }
            Intent request=new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS)
                    .setData(Uri.parse("package:"+getPackageName()));
            startActivity(request);
        } catch (ActivityNotFoundException | SecurityException unavailable) {
            batterySettings();
        }
    }

    private LinearLayout card(String title){
        LinearLayout box=block(content,surface,14);
        text(box,title,17,ink,true,0);
        return box;
    }

    private Switch option(LinearLayout box, String title, int id){
        Switch toggle=new Switch(this);
        toggle.setId(id);
        toggle.setText(title);
        toggle.setTextSize(15);
        toggle.setTextColor(ink);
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
        edit.setTextColor(ink);
        edit.setHintTextColor(muted);
        android.graphics.drawable.GradientDrawable background=bg(soft,9);
        background.setStroke(Math.max(1,dp(.75f)),lineColor);
        edit.setBackground(background);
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
        TextView title=text(left,label,15,ink,false,0);
        title.setLabelFor(id);
        text(left,hint,12,muted,false,4);
        EditText edit=field(id,InputType.TYPE_CLASS_NUMBER,label);
        edit.setGravity(Gravity.END|Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(dp(92),-2);
        p.leftMargin=dp(5);
        line.addView(edit,p);
        return edit;
    }

    private EditText stringField(LinearLayout box,String label,String hint,boolean secret,int id){
        TextView title=text(box,label,14,ink,true,12);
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
        maxSessions.setText(String.valueOf(s.maxSessions));
        http.setChecked(s.http);
        https.setChecked(s.https);
        splice.setChecked(s.splice);
        extended.setChecked(s.extended);
        budget.setText(String.valueOf(s.budgetMB));
        idle.setText(String.valueOf(s.idleMinutes));
        stop.setText(String.valueOf(s.stopMinutes));
        keepAwake.setChecked(s.keepAwake);
        randomWifi.setChecked(s.randomWifi);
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
        int sessions=read(maxSessions,LocalProxy.MIN_SESSIONS,LocalProxy.MAX_SESSIONS,
                tr("Concurrent TCP and UDP connections","동시 TCP·UDP 연결"));
        if(sessions<0)return;
        int cap=read(budget,0,999999,tr("Data limit (MB)","데이터 한도(MB)"));
        if(cap<0)return;
        int timeout=read(idle,0,1440,tr("Idle timeout (minutes)","미사용 시간(분)"));
        if(timeout<0)return;
        int duration=read(stop,0,1440,tr("Stop timer (minutes)","자동 종료 시간(분)"));
        if(duration<0)return;
        String ssid=name==null?"":name.getText().toString();
        String password=pass==null?"":pass.getText().toString();
        if(randomWifi.isChecked()){ssid="";password="";}
        if(password.isEmpty()&&ssid.equals(savedName))ssid="";
        if(!RelaySettings.validWifi(ssid,password)){
            if(ssid.trim().isEmpty()||!ssid.matches("[ -~]{1,32}"))
                fail(name,tr("Use 1–32 printable ASCII characters for the Wi-Fi name.","이름은 영문·숫자·기호 1~32자로 입력하세요."));
            else fail(pass,tr("Enter 8–63 printable ASCII characters when setting a new name or password.","이름이나 암호를 변경하면 암호를 영문·숫자·기호 8~63자로 지정하세요."));
            return;
        }
        if(!http.isChecked()&&!https.isChecked()){show(tr("Keep HTTP or HTTPS enabled.","HTTP와 HTTPS 중 하나 이상을 켜세요."));return;}
        RelaySettings draft=new RelaySettings(p,timeout,duration,cap,discovery.isChecked(),
                page.isChecked(),http.isChecked(),https.isChecked(),language.getCheckedRadioButtonId()==13,
                keepAwake.isChecked(),randomWifi.isChecked(),ssid,password,sessions,splice.isChecked(),extended.isChecked());
        saveButton.setEnabled(false);
        cancelButton.setEnabled(false);
        new Thread(()->{
            try{
                draft.save(getApplicationContext());
                runOnUiThread(()->{
                    if(isFinishing()||isDestroyed())return;
                    korean=draft.korean;
                    show(RelayService.running==null?tr("Settings saved.","설정을 저장했어요."):
                            tr("Connection changes apply next session.","연결 설정은 다음에 Wi-Fi를 열 때 적용됩니다."));
                    finish();
                });
            }catch(GeneralSecurityException | IOException | RuntimeException e){
                runOnUiThread(()->{
                    if(isFinishing()||isDestroyed())return;
                    saveButton.setEnabled(true);
                    cancelButton.setEnabled(true);
                    show(tr("Could not save settings. Unlock the phone and retry.","설정을 저장하지 못했어요. 휴대전화 잠금을 풀고 다시 시도하세요."));
                });
            }
        },"zRelay-settings").start();
    }
}
