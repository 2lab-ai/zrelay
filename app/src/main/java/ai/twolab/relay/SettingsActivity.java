package ai.twolab.relay;

import android.content.Intent;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.PowerManager;
import android.provider.Settings;
import android.text.Editable;
import android.text.InputType;
import android.text.TextWatcher;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.view.inputmethod.EditorInfo;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.RadioButton;
import android.widget.RadioGroup;
import android.widget.Switch;
import android.widget.TextView;
import android.window.OnBackInvokedDispatcher;
import java.io.IOException;
import java.security.GeneralSecurityException;
import java.util.Set;
import java.util.TreeSet;

/** Edits a draft. A bar with Save and Discard stays in view while anything differs from the saved settings. */
public final class SettingsActivity extends RelayScreen {
    static final String PORT = "ai.twolab.relay.PORT";
    private EditText port, idle, stop, budget, name, pass, maxSessions;
    private Switch steady, dim, keepAwake, allApps, discovery, page, http, https, extended, randomWifi, splice;
    private RadioGroup language;
    private LinearLayout advanced, savedWifi, macs, battery;
    private Button advancedToggle, saveButton, discardButton;
    private String savedName = "", savedForm = "";
    private RelaySettings loaded;
    private boolean filling, saving, open;
    private Thread comparison;

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        savedName = RelaySettings.storedName(this);
        loaded = RelaySettings.load(this);
        heading(tr("Settings", "설정"));

        LinearLayout speed = card(tr("Speed and battery", "속도와 배터리"), 2);
        steady = toggle(speed, tr("Keep the connection fast", "연결을 빠르게 유지"),
                tr("Asks Android for low-latency Wi-Fi while a laptop uses All apps. Uses more battery.",
                        "노트북이 ‘모든 앱’을 쓰는 동안 Android에 저지연 Wi-Fi를 요청해요. 배터리를 더 써요.")
                        + (SteadyLink.lowLatency(Build.VERSION.SDK_INT) ? tr(" This phone applies it only while zRelay is on the screen. The next choice keeps it there.",
                        " 이 휴대폰은 zRelay 화면이 켜져 있을 때만 적용해요. 아래 설정을 함께 켜면 계속 유지돼요.") : ""), 8);
        steady.setId(20);
        dim = toggle(speed, tr("Keep the screen on, dimmed", "화면을 켠 채 어둡게"),
                tr("After 20 seconds without a touch the screen turns almost black but stays awake. It uses more battery than a screen that is off.",
                        "20초 동안 누르지 않으면 화면이 거의 검게 바뀌고 꺼지지 않아요. 화면을 끌 때보다 배터리를 더 써요."), 8);
        dim.setId(21);
        keepAwake = toggle(speed, tr("Keep sharing when locked", "잠금 상태에서 공유 유지"),
                tr("Traffic goes on with the screen off. Android can also reopen saved Wi-Fi after a drop when no data limit or stop timer is set. Devices then need a new approval.",
                        "화면이 꺼져도 통신이 이어져요. 데이터 한도와 자동 종료가 없으면 끊긴 뒤 Android가 저장된 Wi-Fi를 다시 열 수 있어요. 그때는 기기를 다시 승인해야 해요."), 8);
        keepAwake.setId(14);
        LinearLayout phone = rows(speed);
        battery = item(phone, 0, tr("Allow background use", "백그라운드 사용 허용"), "", v -> batteryExemption());
        if ("samsung".equalsIgnoreCase(Build.MANUFACTURER)) {
            divider(phone);
            item(phone, 0, tr("Never sleeping apps", "절전 예외 앱 열기"), tr("Add zRelay there if sharing stops after lock", "잠근 뒤 끊기면 zRelay를 추가하세요"), v -> galaxySettings());
        }
        divider(phone);
        item(phone, 0, tr("Connection history", "연결 기록"), tr("When sharing started, stopped or dropped", "공유가 시작되고 끊긴 시각"),
                v -> startActivity(new Intent(this, HistoryActivity.class)));

        LinearLayout people = card(tr("Who may connect", "연결할 수 있는 기기"), 14);
        text(people, tr("Every new device needs your approval.", "새 기기는 항상 승인을 받아요."), 14, muted, false, 8);
        allApps = toggle(people, tr("All apps on laptops", "노트북의 모든 앱"),
                tr("An approved laptop uses this phone for every app. Off: web browsing only.",
                        "승인한 노트북의 모든 앱이 휴대폰 인터넷을 써요. 끄면 웹만 쓸 수 있어요."), 8);
        idle = number(people, tr("End an approval after", "승인 자동 만료"),
                tr("Minutes without traffic. 0 keeps it until sharing ends. Set this if devices change often: a new device can receive an approved address.",
                        "통신이 없는 시간(분). 0이면 공유가 끝날 때까지 유지돼요. 새 기기가 승인된 주소를 받을 수 있으니 기기가 자주 바뀌면 설정하세요."), 7);
        stop = number(people, tr("Stop sharing after", "공유 자동 종료"), tr("Minutes. 0 shares until you stop.", "분. 0이면 직접 끌 때까지 공유해요."), 8);
        macs = row(people, true, 0);

        LinearLayout traffic = card(tr("Data limit", "데이터 한도"), 14);
        budget = number(traffic, tr("Limit per session", "한 번에 공유할 양"),
                tr("MB for all devices, uploads and downloads. 0 means no limit. Your carrier may count differently.",
                        "MB. 모든 기기의 송수신을 더해요. 0이면 제한이 없어요. 통신사 집계와 다를 수 있어요."), 11);

        LinearLayout wifi = card(tr("Wi-Fi name and password", "Wi-Fi 이름과 암호"), 14);
        savedWifi = row(wifi, true, 0);
        text(savedWifi, savedName.isEmpty() ? tr("Leave both empty and zRelay creates them the first time you share.", "비워 두면 처음 공유할 때 자동으로 만들어요.")
                : tr("Devices rejoin with the same name and password. The password is encrypted on this phone. Leave it empty to keep it.", "기기가 같은 이름과 암호로 다시 연결돼요. 암호는 이 휴대폰에 암호화해 저장해요. 그대로 쓰려면 비워 두세요."), 14, muted, false, 8);
        name = field(savedWifi, tr("Wi-Fi name", "Wi-Fi 이름"), tr("1–32 characters", "1~32자"), false, 9);
        pass = field(savedWifi, tr("Password", "암호"), savedName.isEmpty() ? tr("8–63 characters", "8~63자") : tr("Saved", "저장됨"), true, 10);
        pass.setOnFocusChangeListener((v, focus) -> { if (focus) secure(); });
        button(savedWifi, tr("New password", "새 암호 만들기"), soft, ink, v -> newPassword());
        text(savedWifi, tr("Android adds DIRECT-zR- to a name that does not start with DIRECT-XX and may shorten it to 32 characters.", "DIRECT-XX로 시작하지 않는 이름 앞에는 DIRECT-zR-이 붙고, 32자까지 잘릴 수 있어요."), 14, muted, false, 12);
        randomWifi = toggle(wifi, tr("Use temporary Android hotspot", "Android 임시 핫스팟 사용"),
                tr("Only if the private Wi-Fi does not open. Android picks a new name and password each time.",
                        "전용 Wi-Fi가 열리지 않을 때만 켜세요. 매번 새 이름과 암호를 써요."), 10);
        randomWifi.setId(15);

        LinearLayout locale = card(tr("Language", "언어"), 14);
        language = new RadioGroup(this);
        language.setOrientation(stacked() ? RadioGroup.VERTICAL : RadioGroup.HORIZONTAL);
        language.setBaselineAligned(false);
        locale.addView(language, new LinearLayout.LayoutParams(-1, -2));
        for (int id = 12; id <= 13; id++) {
            RadioButton choice = new RadioButton(this);
            choice.setId(id);
            choice.setText(id == 12 ? "English" : "한국어");
            choice.setTextColor(ink);
            choice.setTextSize(16);
            flow(choice);
            choice.setMinHeight(dp(52));
            language.addView(choice, stacked() ? new RadioGroup.LayoutParams(-1, -2) : new RadioGroup.LayoutParams(0, -2, 1));
        }

        LinearLayout expert = card(tr("Advanced", "고급"), 14);
        text(expert, tr("Protocols, ports and transfers. Most people never need these.", "프로토콜, 포트, 전송 방식이에요. 대부분은 바꿀 필요가 없어요."), 14, muted, false, 8);
        advancedToggle = button(expert, "", soft, ink, v -> showAdvanced(!open));
        ((LinearLayout.LayoutParams) advancedToggle.getLayoutParams()).topMargin = dp(14);
        advanced = row(expert, true, 0);
        drawAdvanced();

        LinearLayout about = list(content, 14);
        item(about, 0, tr("Privacy policy", "개인정보 처리방침"), "", v -> openPrivacy());
        divider(about);
        item(about, 0, tr("Our manifesto", "사용자 권리 선언"), "", v -> startActivity(new Intent(this, ManifestoActivity.class)));
        text(content, "2lab.ai  ·  zRelay " + version(), 14, muted, false, 18);

        LinearLayout answers = row(dock, true, 0);
        TextView unsaved = text(answers, RelayService.running == null ? tr("You have unsaved changes.", "저장하지 않은 변경이 있어요.")
                : tr("Unsaved. Speed, battery and language apply at once, the rest next time you share.", "저장하지 않았어요. 속도·배터리·언어는 바로, 나머지는 다음 공유부터 적용돼요."), 14, ink, false, 0);
        if (low()) unsaved.setVisibility(View.GONE);
        LinearLayout pair = row(answers, false, low() ? 0 : 10);
        discardButton = button(pair, tr("Discard", "되돌리기"), soft, ink, v -> { populate(loaded); restoreNames(); changed(); });
        saveButton = button(pair, tr("Save", "저장"), ink, surface, v -> save());
        LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) saveButton.getLayoutParams();
        p.width = 0;
        p.weight = 1;

        // Linked choices come last, after every view exists.
        allApps.setOnCheckedChangeListener((v, on) -> {
            if (filling) return;
            if (on) { discovery.setChecked(true); extended.setChecked(true); }
            else if (discovery.isChecked() && extended.isChecked()) extended.setChecked(false);
            changed();
        });
        android.widget.CompoundButton.OnCheckedChangeListener parts = (v, on) -> {
            boolean both = discovery.isChecked() && extended.isChecked();
            if (allApps.isChecked() != both) allApps.setChecked(both);
            page.setEnabled(discovery.isChecked());
            changed();
        };
        discovery.setOnCheckedChangeListener(parts);
        extended.setOnCheckedChangeListener(parts);
        http.setOnCheckedChangeListener((v, on) -> keepOne(http, https, on));
        https.setOnCheckedChangeListener((v, on) -> keepOne(https, http, on));
        randomWifi.setOnCheckedChangeListener((v, on) -> { savedWifi.setVisibility(on ? View.GONE : View.VISIBLE); changed(); });
        for (Switch v : new Switch[]{steady, dim, keepAwake, page, splice}) v.setOnCheckedChangeListener((b, on) -> changed());
        language.setOnCheckedChangeListener((g, id) -> changed());
        TextWatcher typed = new TextWatcher() {
            @Override public void beforeTextChanged(CharSequence s, int start, int count, int after) {}
            @Override public void onTextChanged(CharSequence s, int start, int before, int count) {}
            @Override public void afterTextChanged(Editable s) { changed(); }
        };
        for (EditText v : new EditText[]{port, idle, stop, budget, name, pass, maxSessions}) v.addTextChangedListener(typed);

        populate(loaded);
        restoreNames();
        savedForm = form();
        // The Wi-Fi draft survives rotation in memory only, never in Android's saved state.
        Object kept = getLastNonConfigurationInstance();
        if (kept instanceof String[]) {
            name.setText(((String[]) kept)[0]);
            pass.setText(((String[]) kept)[1]);
            if (pass.length() > 0) secure();
        }
        showAdvanced(saved != null && saved.getBoolean("advanced"));
        content.setFocusableInTouchMode(true);
        content.requestFocus();
        if (Build.VERSION.SDK_INT >= 33) Back.watch(this);
        changed();
        if (saved == null) showPort(getIntent());
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        showPort(intent);
    }

    /** The home screen names the port as the cause, so this opens at that field. */
    private void showPort(Intent intent) {
        if (!intent.getBooleanExtra(PORT, false)) return;
        showAdvanced(true);
        port.post(port::requestFocus);
    }

    @Override public Object onRetainNonConfigurationInstance() {
        return new String[]{name.getText().toString(), pass.getText().toString()};
    }

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        state.putBoolean("advanced", open);
    }

    private void drawAdvanced() {
        section(tr("Web proxy", "웹 프록시"));
        http = toggle(advanced, "HTTP  ·  80", tr("Plain HTTP can expose addresses, passwords and page contents. Turn it off for HTTPS only.",
                "일반 HTTP는 주소와 비밀번호, 페이지 내용이 노출될 수 있어요. HTTPS만 허용하려면 끄세요."), 4);
        http.setId(4);
        https = toggle(advanced, "HTTPS  ·  443", "", 0);
        https.setId(5);
        port = number(advanced, tr("Port", "포트"), tr("1024–65535, not 48787", "1024~65535, 48787 제외"), 3);

        section(tr("Laptop setup", "노트북 연결"));
        discovery = toggle(advanced, tr("Auto proxy discovery", "프록시 자동 검색"),
                tr("Connect finds this phone by its public key on the private Wi-Fi. zRelay also serves /wpad.dat on port 80 when it is free.",
                        "전용 Wi-Fi에서 앱의 공개 키로 Connect가 이 휴대폰을 찾아요. 80번 포트를 쓸 수 있으면 /wpad.dat도 제공해요."), 4);
        discovery.setId(1);
        page = toggle(advanced, tr("Open the setup page", "연결 안내 자동 열기"), "", 0);
        page.setId(2);
        extended = toggle(advanced, tr("TCP, UDP and ping", "TCP·UDP와 ping"),
                tr("An approved laptop can reach ports 1–65535 and ping (ICMP Echo) on public hosts, including 80 and 443 whatever the web settings are. With discovery off, you approve the laptop by hand. Use encrypted connections.",
                        "승인한 노트북이 공인 주소의 1~65535번 포트와 ping(ICMP Echo)을 써요. 웹 설정과 관계없이 80번과 443번도 포함돼요. 자동 검색이 꺼져 있으면 노트북을 따로 승인해요. 암호화된 연결을 쓰세요."), 0);
        extended.setId(18);

        section(tr("Connections and transfers", "연결과 전송"));
        maxSessions = number(advanced, tr("Connections at once", "동시 연결 수"),
                tr(LocalProxy.MIN_SESSIONS + "–" + LocalProxy.MAX_SESSIONS + " for all devices. Direct connections stop at 192. Your phone may support fewer.",
                        LocalProxy.MIN_SESSIONS + "~" + LocalProxy.MAX_SESSIONS + ", 모든 기기 합계. 직접 연결은 192개까지예요. 휴대폰에 따라 더 적을 수 있어요."), 16);
        splice = toggle(advanced, tr("Kernel transfer (splice)", "커널 전송(splice)"),
                tr("Copies less data in large transfers. A data limit or an unsupported phone uses the standard transfer.",
                        "큰 파일을 보낼 때 복사를 줄여요. 데이터 한도를 쓰거나 지원하지 않는 휴대폰에서는 일반 전송을 써요."), 8);
        splice.setId(17);
        Button compare = button(advanced, tr("Compare on this phone", "이 휴대폰에서 속도 비교"), soft, ink, v -> {});
        TextView result = text(advanced, tr("Local test only. No mobile data used.", "휴대폰 안에서만 재요. 모바일 데이터는 쓰지 않아요."), 14, muted, false, 8);
        result.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        compare.setOnClickListener(v -> comparePaths(compare, result));

        section(tr("Reset", "초기화"));
        button(advanced, tr("Restore defaults", "기본값으로 돌리기"), soft, ink, v -> {
            // The language and the Wi-Fi name and password are personal. They stay.
            boolean ko = language.getCheckedRadioButtonId() == 13;
            populate(RelaySettings.DEFAULT);
            language.check(ko ? 13 : 12);
            changed();
            show(tr("Defaults filled in. Save to keep them.", "기본값을 채웠어요. 저장해야 적용돼요."));
        });
    }

    private void section(String title) { text(advanced, title, 17, ink, true, 24); }

    private void showAdvanced(boolean show) {
        open = show;
        advanced.setVisibility(show ? View.VISIBLE : View.GONE);
        advancedToggle.setText(show ? tr("Hide advanced settings", "고급 설정 접기") : tr("Show advanced settings", "고급 설정 펼치기"));
    }

    private LinearLayout card(String title, int top) {
        LinearLayout box = block(content, surface, top);
        text(box, title, 19, ink, true, 0);
        return box;
    }

    /** Tappable lines inside a card. */
    private LinearLayout rows(LinearLayout box) {
        LinearLayout v = row(box, true, 12);
        v.setBackground(bg(soft, 12));
        v.setClipToOutline(true);
        return v;
    }

    private String version() {
        try { return getPackageManager().getPackageInfo(getPackageName(), 0).versionName; }
        catch (android.content.pm.PackageManager.NameNotFoundException unknown) { return ""; }
    }

    // The draft.

    private String form() {
        StringBuilder all = new StringBuilder();
        for (Switch v : new Switch[]{keepAwake, discovery, page, http, https, extended, randomWifi, splice}) all.append(v.isChecked() ? '1' : '0');
        for (EditText v : new EditText[]{port, idle, stop, budget, maxSessions}) all.append('\n').append(v.getText());
        all.append('\n').append(language.getCheckedRadioButtonId());
        if (!randomWifi.isChecked()) all.append('\n').append(name.getText()).append('\n').append(pass.getText());
        return all.toString();
    }

    private boolean pathChanged() { return !form().equals(savedForm); }
    private boolean powerChanged() { return steady.isChecked() != loaded.steady || dim.isChecked() != loaded.dim; }
    private boolean dirty() { return pathChanged() || powerChanged(); }

    private void changed() {
        if (filling || saveButton == null) return;
        dock.setVisibility(dirty() ? View.VISIBLE : View.GONE);
    }

    @Override void leave() {
        if (saving) return;
        if (!dirty()) { finish(); return; }
        Sheet s = new Sheet(tr("Save your changes?", "변경을 저장할까요?"));
        s.button(tr("Save", "저장"), true, this::save);
        s.button(tr("Discard", "저장 안 함"), false, this::finish);
        s.button(tr("Keep editing", "계속 수정"), false, null);
        s.show();
    }

    @SuppressWarnings("deprecation")
    @Override public void onBackPressed() { leave(); }

    /** Android 13 and later deliver Back here. The class loads only where the interface exists. */
    private static final class Back {
        static void watch(SettingsActivity screen) {
            screen.getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    OnBackInvokedDispatcher.PRIORITY_DEFAULT, screen::leave);
        }
    }

    private void populate(RelaySettings s) {
        filling = true;
        steady.setChecked(s.steady);
        dim.setChecked(s.dim);
        keepAwake.setChecked(s.keepAwake);
        language.check(s.korean ? 13 : 12);
        discovery.setChecked(s.discovery);
        extended.setChecked(s.extended);
        allApps.setChecked(s.allApps());
        page.setChecked(s.openPage);
        page.setEnabled(s.discovery);
        port.setText(String.valueOf(s.port));
        maxSessions.setText(String.valueOf(s.maxSessions));
        http.setChecked(s.http);
        https.setChecked(s.https);
        splice.setChecked(s.splice);
        budget.setText(String.valueOf(s.budgetMB));
        idle.setText(String.valueOf(s.idleMinutes));
        stop.setText(String.valueOf(s.stopMinutes));
        randomWifi.setChecked(s.randomWifi);
        filling = false;
    }

    private void restoreNames() {
        name.setText(savedName);
        pass.setText("");
        name.setError(null);
        pass.setError(null);
    }

    private void keepOne(Switch toggled, Switch other, boolean on) {
        if (!filling && !on && !other.isChecked()) {
            toggled.setChecked(true);
            show(tr("Keep HTTP or HTTPS on.", "HTTP와 HTTPS 중 하나는 켜 두세요."));
        }
        changed();
    }

    private void newPassword() {
        secure();
        if (name.getText().toString().trim().isEmpty()) name.setText(savedName.isEmpty() ? WifiProfile.newName() : savedName);
        pass.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS | InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD);
        pass.setText(WifiProfile.newPassword());
        show(tr("Save to use it. Every device then needs the new password.", "저장하면 적용돼요. 기기마다 새 암호로 다시 연결해야 해요."));
    }

    private void secure() { getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE); }

    private void save() {
        if (saving) return;
        if (!pathChanged()) {
            RelaySettings power = withPower(loaded);
            power.savePower(this);
            applyNow(power);
            show(tr("Saved.", "저장했어요."));
            finish();
            return;
        }
        int p = read(port, 1024, 65535, tr("Port", "포트"));
        if (p < 0) return;
        if (p == RelaySettings.DISCOVERY_PORT) { fail(port, tr("Port 48787 is reserved for discovery.", "48787은 자동 연결 전용 포트예요.")); return; }
        int sessions = read(maxSessions, LocalProxy.MIN_SESSIONS, LocalProxy.MAX_SESSIONS, tr("Connections at once", "동시 연결 수"));
        if (sessions < 0) return;
        int cap = read(budget, 0, 999999, tr("Data limit (MB)", "데이터 한도(MB)"));
        if (cap < 0) return;
        int timeout = read(idle, 0, 1440, tr("Approval time (minutes)", "승인 만료 시간(분)"));
        if (timeout < 0) return;
        int duration = read(stop, 0, 1440, tr("Stop timer (minutes)", "자동 종료 시간(분)"));
        if (duration < 0) return;
        String ssid = name.getText().toString(), password = pass.getText().toString();
        if (randomWifi.isChecked()) { ssid = ""; password = ""; }
        if (password.isEmpty() && ssid.equals(savedName)) ssid = "";
        if (!RelaySettings.validWifi(ssid, password)) {
            if (ssid.trim().isEmpty() || !ssid.matches("[ -~]{1,32}"))
                fail(name, tr("Use 1–32 printable ASCII characters for the Wi-Fi name.", "이름은 영문·숫자·기호 1~32자로 입력하세요."));
            else fail(pass, tr("Enter 8–63 printable ASCII characters when you set a new name or password.", "이름이나 암호를 바꾸면 암호를 영문·숫자·기호 8~63자로 입력하세요."));
            return;
        }
        if (!http.isChecked() && !https.isChecked()) { show(tr("Keep HTTP or HTTPS on.", "HTTP와 HTTPS 중 하나는 켜 두세요.")); return; }
        RelaySettings draft = new RelaySettings(p, timeout, duration, cap, discovery.isChecked(), page.isChecked(), http.isChecked(),
                https.isChecked(), language.getCheckedRadioButtonId() == 13, keepAwake.isChecked(), randomWifi.isChecked(), ssid, password,
                sessions, splice.isChecked(), extended.isChecked(), steady.isChecked(), dim.isChecked());
        saving = true;
        saveButton.setEnabled(false);
        discardButton.setEnabled(false);
        new Thread(() -> {
            boolean ok;
            try {
                draft.save(getApplicationContext());
                ok = true;
            } catch (GeneralSecurityException | IOException | RuntimeException failed) { ok = false; }
            boolean done = ok;
            runOnUiThread(() -> {
                saving = false;
                if (done) applyNow(draft);
                if (isFinishing() || isDestroyed()) return;
                if (done) {
                    korean = draft.korean;
                    show(RelayService.running == null ? tr("Saved.", "저장했어요.") : tr("Saved. Connection settings apply next time you share.", "저장했어요. 연결 설정은 다음 공유부터 적용돼요."));
                    finish();
                } else {
                    saveButton.setEnabled(true);
                    discardButton.setEnabled(true);
                    show(tr("Could not save. Unlock the phone and retry.", "저장하지 못했어요. 휴대폰 잠금을 풀고 다시 시도하세요."));
                }
            });
        }, "zRelay-settings").start();
    }

    private RelaySettings withPower(RelaySettings s) {
        return new RelaySettings(s.port, s.idleMinutes, s.stopMinutes, s.budgetMB, s.discovery, s.openPage, s.http, s.https, s.korean,
                s.keepAwake, s.randomWifi, "", "", s.maxSessions, s.splice, s.extended, steady.isChecked(), dim.isChecked());
    }

    /** Neither the language nor the two power choices need a new connection. */
    private static void applyNow(RelaySettings s) {
        RelayService live = RelayService.running;
        if (live != null) live.apply(s);
    }

    private int read(EditText field, int low, int high, String label) {
        try {
            int n = Integer.parseInt(field.getText().toString());
            if (n >= low && n <= high) return n;
        } catch (NumberFormatException ignored) { /* Same message for text and range. */ }
        fail(field, tr(label + ": " + low + " to " + high, label + ": " + low + "~" + high));
        return -1;
    }

    private void fail(EditText field, String message) {
        if (field == port || field == maxSessions) showAdvanced(true);
        field.post(() -> {
            field.requestFocus();
            field.setError(message);
        });
        show(message);
    }

    // Fields.

    private EditText edit(int id, int type, String label) {
        EditText v = new EditText(this);
        v.setId(id);
        v.setSingleLine();
        v.setInputType(type);
        v.setTextSize(17);
        v.setTextColor(ink);
        v.setHintTextColor(muted);
        GradientDrawable background = bg(soft, 10);
        background.setStroke(Math.max(1, dp(1)), muted);
        v.setBackground(background);
        v.setPadding(dp(12), dp(8), dp(12), dp(8));
        v.setMinHeight(dp(50));
        v.setTypeface(Typeface.MONOSPACE);
        v.setSelectAllOnFocus(true);
        v.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        v.setImeOptions(EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING);
        return v;
    }

    private EditText number(LinearLayout box, String label, String hint, int id) {
        LinearLayout line = row(box, largeText(), 16);
        TextView title = text(line, label, 16, ink, false, 0);
        title.setLabelFor(id);
        EditText v = edit(id, InputType.TYPE_CLASS_NUMBER, label);
        v.setGravity(Gravity.END | Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(largeText() ? -1 : dp(104), -2);
        if (largeText()) p.topMargin = dp(8);
        else p.leftMargin = dp(12);
        line.addView(v, p);
        text(box, hint, 14, muted, false, 8);
        return v;
    }

    private EditText field(LinearLayout box, String label, String hint, boolean secret, int id) {
        TextView title = text(box, label, 16, ink, false, 16);
        title.setLabelFor(id);
        EditText v = edit(id, InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
                | (secret ? InputType.TYPE_TEXT_VARIATION_PASSWORD : InputType.TYPE_TEXT_VARIATION_NORMAL), label);
        v.setHint(hint);
        // Keep Wi-Fi credentials out of Android saved instance state.
        v.setSaveEnabled(false);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, -2);
        p.topMargin = dp(8);
        box.addView(v, p);
        return v;
    }

    // Remembered Macs. Forgetting acts at once, because it also blocks a live connection.

    private void drawMacs() {
        macs.removeAllViews();
        Set<String> keys = new TreeSet<>(new RememberedMacs(this).keys());
        if (keys.isEmpty()) return;
        text(macs, tr("Remembered Macs", "기억한 Mac"), 17, ink, true, 24);
        text(macs, tr("They connect without asking. Forgetting a Mac also blocks its current connection.",
                "묻지 않고 연결돼요. 잊으면 지금 연결도 차단해요."), 14, muted, false, 8);
        for (String key : keys) {
            LinearLayout line = row(macs, false, 10);
            text(line, MacTrust.code(key), 16, ink, true, 0).setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
            button(line, tr("Forget", "잊기"), soft, ink, v -> {
                RelayService live = RelayService.running;
                if (live != null) live.forget(key);
                else new RememberedMacs(this).update(key, false);
                drawMacs();
            }).setContentDescription(tr("Forget ", "잊기: ") + MacTrust.code(key));
        }
    }

    // Android's own screens.

    private boolean exempt() {
        PowerManager power = getSystemService(PowerManager.class);
        return power != null && power.isIgnoringBatteryOptimizations(getPackageName());
    }

    private void batteryExemption() {
        Intent list = new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS);
        Intent ask = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).setData(Uri.parse("package:" + getPackageName()));
        if (!(exempt() ? open(list, appDetails()) : open(ask, list, appDetails())))
            show(tr("Open Settings → Apps → zRelay → Battery.", "설정 → 애플리케이션 → zRelay → 배터리를 여세요."));
    }

    private void galaxySettings() {
        if (!open(new Intent("com.samsung.android.sm.ACTION_OPEN_CHECKABLE_LISTACTIVITY")
                .setPackage("com.samsung.android.lool").putExtra("activity_type", 2)))
            show(tr("Open Settings → Battery → Background usage limits → Never sleeping apps.",
                    "설정 → 배터리 → 백그라운드 앱 사용 제한 → 절전 예외 앱을 여세요."));
    }

    @Override protected void onResume() {
        super.onResume();
        drawMacs();
        detail(battery, exempt() ? tr("Allowed", "허용됨") : tr("Not allowed. Android may stop sharing after lock.", "허용 안 됨. 잠근 뒤 Android가 공유를 멈출 수 있어요."));
    }

    private void comparePaths(Button button, TextView result) {
        if (comparison != null) return;
        button.setEnabled(false);
        result.setText(tr("Comparing local transfers…", "휴대폰 안에서 속도를 비교하고 있어요…"));
        comparison = new Thread(() -> {
            String summary;
            try {
                LocalProxy.Kernel kernel = KernelRelay.available();
                if (kernel == null) throw new IOException("Unavailable");
                RelayComparison.Result rates = RelayComparison.run(kernel);
                summary = String.format(java.util.Locale.ROOT, tr(
                        "Inside this phone, MiB/s\nStandard %.1f   Kernel %.1f\nInternet speed can differ.",
                        "휴대폰 안에서 잰 값, MiB/s\n일반 %.1f   커널 %.1f\n인터넷 속도는 다를 수 있어요."), rates.standard, rates.splice);
            } catch (Exception | LinkageError failed) {
                summary = tr("Could not compare. The standard transfer still works.", "비교하지 못했어요. 일반 전송은 쓸 수 있어요.");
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
}
