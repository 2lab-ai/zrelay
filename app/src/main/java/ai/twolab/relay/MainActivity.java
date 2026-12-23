package ai.twolab.relay;

import android.Manifest;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.ColorStateList;
import android.graphics.drawable.GradientDrawable;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.provider.Settings;
import android.text.SpannableString;
import android.text.Spanned;
import android.text.style.RelativeSizeSpan;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.view.accessibility.AccessibilityManager;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** Home. One title, one action. Sharing also shows what moves, how the internet answers and who uses it. */
public final class MainActivity extends RelayScreen {
    private static final int PERMISSION = 8, CONSENT = 9, ADD = 10;
    private final Handler clock = new Handler(Looper.getMainLooper());
    private RequestPanel requests;
    private LinearLayout home, live, limit, devices, add, start;
    private View busy;
    private TextView title, sentence, used;
    private WifiHandoff handoff = new WifiHandoff();
    private WifiHandoff.Link blockedBy = WifiHandoff.Link.CONNECTED;
    private boolean resumed, launching, restarting;
    private String shownDevices = "", shownStart = "";
    private Runnable traffic;
    private final Map<String, HomeState.Speed> speeds = new HashMap<>();
    private final Map<String, DeviceRow> rows = new HashMap<>();
    private final TextView[] rates = new TextView[2];
    private LinearLayout flow, internet, usage;
    private FlowView chart;
    private TextView netWord, netValue, total;
    private final Runnable checkWifi = this::continueStart;
    private final Runnable refresh = new Runnable() {
        @Override public void run() {
            // A start that another instance of this screen began goes on here after a rotation.
            continueStart();
            render();
            clock.postDelayed(this, 800);
        }
    };

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        Object retained = getLastNonConfigurationInstance();
        if (retained instanceof WifiHandoff) handoff = (WifiHandoff) retained;
        head.setVisibility(View.GONE);
        requests = new RequestPanel(this, this::render, () -> addData(RelayService.running), saved);
        home = row(content, true, 0);
        ((LinearLayout.LayoutParams) home.getLayoutParams()).weight = 1;
        LinearLayout top = row(home, false, 4);
        // The symbol stays in its place when a long title takes more lines.
        top.setGravity(Gravity.TOP);
        title = text(top, "", 27, ink, true, 8);
        title.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        icon(top, R.drawable.ic_tune, tr("Settings", "설정"), v -> openSettings(false));
        sentence = text(home, "", 16, muted, false, 8);
        sentence.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);

        LinearLayout middle = row(home, true, 0);
        ((LinearLayout.LayoutParams) middle.getLayoutParams()).weight = 1;
        middle.setGravity(Gravity.CENTER);
        ProgressBar wheel = new ProgressBar(this);
        wheel.setIndeterminateTintList(ColorStateList.valueOf(ink));
        middle.addView(wheel, new LinearLayout.LayoutParams(dp(56), dp(56)));
        busy = middle;

        live = row(home, true, 16);
        flow = row(live, true, 8);
        LinearLayout ways = row(flow, stacked(), 0);
        for (int way = 0; way < 2; way++) {
            LinearLayout one = row(ways, true, stacked() && way > 0 ? 12 : 0);
            if (!stacked()) stretch(one);
            TextView name = text(one, way == 0 ? tr("Download", "받기") : tr("Upload", "보내기"), 14, muted, false, 0);
            GradientDrawable key = bg(getColor(way == 0 ? R.color.down : R.color.up), 2);
            key.setSize(dp(10), dp(10));
            name.setCompoundDrawablePadding(dp(6));
            name.setCompoundDrawablesRelativeWithIntrinsicBounds(key, null, null, null);
            rates[way] = text(one, "", 30, ink, true, 6);
            rates[way].setAccessibilityHeading(false);
            steady(rates[way]);
        }
        chart = new FlowView(this, getColor(R.color.down), getColor(R.color.up), soft);
        LinearLayout.LayoutParams wide = new LinearLayout.LayoutParams(-1, dp(low() ? 56 : 88));
        wide.topMargin = dp(12);
        flow.addView(chart, wide);
        internet = row(live, false, 12);
        internet.setMinimumHeight(dp(44));
        text(internet, tr("Internet", "인터넷"), 16, muted, false, 0);
        netWord = value(internet, ink);
        netValue = value(internet, ink);
        usage = row(live, false, 0);
        usage.setMinimumHeight(dp(44));
        text(usage, tr("Used in this session", "이번 공유에서 사용"), 16, muted, false, 0);
        total = value(usage, ink);
        limit = row(live, false, 0);
        used = text(limit, "", 16, ink, false, 0);
        button(limit, Trouble.Fix.ADD_DATA.label(korean), v -> addData(RelayService.running));
        devices = row(live, true, 12);
        add = row(live, true, 28);
        text(add, tr("Add a device", "기기 추가"), 18, ink, true, 0);
        LinearLayout tiles = row(add, stacked(), 12);
        for (boolean phone : new boolean[]{false, true}) {
            Button b = button(tiles, phone ? tr("Other phone", "다른 휴대폰") : tr("Laptop", "노트북"), v -> addDevice(phone));
            b.setId(phone ? android.R.id.button2 : android.R.id.button1);
            if (!stacked()) stretch(b);
        }
        ((LinearLayout.LayoutParams) button(live, tr("Stop sharing", "공유 종료"), v -> stop()).getLayoutParams()).topMargin = dp(36);
        start = row(dock, !low(), 0);
    }

    /** A value at the end of a line, as wide as its text. */
    private TextView value(LinearLayout line, int color) {
        TextView v = text(line, "", 16, color, false, 0);
        LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) v.getLayoutParams();
        p.width = -2;
        p.weight = 0;
        p.leftMargin = dp(12);
        steady(v);
        return v;
    }

    private void addDevice(boolean phone) {
        startActivityForResult(new Intent(this, AddDeviceActivity.class).putExtra(AddDeviceActivity.PHONE, phone), ADD);
    }

    // Starting and stopping.

    private void begin() {
        RelaySettings options = RelaySettings.load(this);
        if (SharingNotice.required(options.noticeAccepted(this), hasWifiPermission()))
            startActivityForResult(new Intent(this, ConsentActivity.class), CONSENT);
        else requestAccess();
    }

    private void stop() {
        handoff.cancel();
        restarting = false;
        clock.removeCallbacksAndMessages(null);
        RelayService r = RelayService.running;
        if (r != null) r.finish(null);
        launching = false;
        if (resumed) refresh.run();
    }

    private void restart() {
        stop();
        restarting = true;
        // Give Android a moment to close the previous network.
        clock.postDelayed(() -> {
            restarting = false;
            begin();
        }, 3000);
        render();
    }

    @Override protected void onActivityResult(int code, int result, Intent data) {
        super.onActivityResult(code, result, data);
        if (code == CONSENT && result == RESULT_OK) requestAccess();
        if (code == ADD && result == AddDeviceActivity.RESTART) restart();
    }

    private String wifiPermission() {
        return Build.VERSION.SDK_INT >= 33 ? Manifest.permission.NEARBY_WIFI_DEVICES : Manifest.permission.ACCESS_FINE_LOCATION;
    }

    private boolean hasWifiPermission() {
        return checkSelfPermission(wifiPermission()) == PackageManager.PERMISSION_GRANTED;
    }

    private void requestAccess() {
        boolean granted = hasWifiPermission();
        handoff.begin(RelaySettings.revision(this), granted, SystemClock.elapsedRealtime());
        RelayService.trouble = null;
        if (granted) continueStart();
        else requestPermissions(Build.VERSION.SDK_INT >= 33
                ? new String[]{wifiPermission(), Manifest.permission.POST_NOTIFICATIONS}
                : new String[]{Manifest.permission.ACCESS_COARSE_LOCATION, wifiPermission()}, PERMISSION);
    }

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        requests.save(state);
    }

    // Retain only the pending tap across rotation. A cold launch never resumes a request.
    @Override public Object onRetainNonConfigurationInstance() { return handoff; }

    // Android does not let ordinary apps leave another network. Its Wi-Fi settings do, in two taps.
    // They open inside this task, so zRelay can come back by itself. The smaller Wi-Fi panel opens the
    // network in a task of its own, and Android then refuses the way back.
    private void openWifiSettings() {
        if (open(new Intent(Settings.ACTION_WIFI_SETTINGS), new Intent(Settings.Panel.ACTION_WIFI)))
            show(blockedBy == WifiHandoff.Link.OFF ? tr("Turn Wi-Fi on.", "Wi-Fi를 켜세요.")
                    : tr("Tap the connected network, then Disconnect.", "연결된 네트워크를 누르고 ‘연결 해제’를 누르세요."));
        clock.removeCallbacks(watch);
        clock.postDelayed(watch, 500);
    }

    /** Follows the network while Android's settings are open, then returns and goes on without a tap. */
    private final Runnable watch = new Runnable() {
        @Override public void run() {
            clock.removeCallbacks(this);
            if (!handoff.leaving()) return;
            long now = SystemClock.elapsedRealtime();
            if (handoff.expired(now)) {
                if (!resumed) return;
                handoff.cancel();
                RelayService.trouble = wifiStep();
                render();
                return;
            }
            WifiHandoff.Link link = WifiHandoffNetwork.read(MainActivity.this, RelaySettings.load(MainActivity.this).randomWifi);
            if (link == WifiHandoff.Link.CONNECTED || link == WifiHandoff.Link.OFF) blockedBy = link;
            switch (handoff.follow(link, resumed, othersOpen())) {
                case CONTINUE:
                    handoff.returned(now);
                    continueStart();
                    return;
                case RETURN:
                    startActivity(new Intent(MainActivity.this, MainActivity.class)
                            .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP));
                    break;
                case TELL:
                    show(tr("Go back to zRelay to continue.", "zRelay로 돌아오면 이어서 시작해요."));
                    break;
                default: break;
            }
            clock.postDelayed(this, 500);
        }
    };

    private Trouble wifiStep() { return blockedBy == WifiHandoff.Link.OFF ? Trouble.WIFI_OFF : Trouble.WIFI_JOINED; }

    private void continueStart() {
        clock.removeCallbacks(checkWifi);
        if (!resumed || !handoff.checking()) return;
        RelaySettings options = RelaySettings.load(this);
        boolean allowed = RelayService.running == null && hasWifiPermission() && options.noticeAccepted(this);
        WifiHandoff.Link link = allowed ? WifiHandoffNetwork.read(this, options.randomWifi) : WifiHandoff.Link.UNKNOWN;
        if (link == WifiHandoff.Link.CONNECTED || link == WifiHandoff.Link.OFF) blockedBy = link;
        switch (handoff.check(link, RelaySettings.revision(this), allowed, SystemClock.elapsedRealtime())) {
            case OPEN_SETTINGS: openWifiSettings(); break;
            case RETRY: clock.postDelayed(checkWifi, 200); break;
            case STOP:
                if (RelayService.running == null) RelayService.trouble =
                        link == WifiHandoff.Link.FREE ? null
                                : link == WifiHandoff.Link.CONNECTED || link == WifiHandoff.Link.OFF ? wifiStep()
                                : hasWifiPermission() ? Trouble.WIFI_UNAVAILABLE : RelayService.permission();
                break;
            case START: launch(); break;
            default: return;
        }
        render();
    }

    private void launch() {
        try {
            RelayService.trouble = null;
            launching = true;
            startForegroundService(new Intent(this, RelayService.class).setAction(RelayService.START));
            clock.postDelayed(() -> { launching = false; render(); }, 1500);
        } catch (RuntimeException refused) {
            launching = false;
            RelayService.trouble = Trouble.BLOCKED_START;
        }
    }

    @Override public void onRequestPermissionsResult(int code, String[] names, int[] grants) {
        super.onRequestPermissionsResult(code, names, grants);
        if (code != PERMISSION || !handoff.pending()) return;
        boolean granted = hasWifiPermission();
        handoff.permissionResult(granted);
        if (granted) continueStart();
        else {
            RelayService.trouble = RelayService.permission();
            render();
        }
    }

    // Lifecycle.

    @Override protected void onResume() {
        super.onResume();
        if (RelaySettings.isKorean(this) != korean) {
            recreate();
            return;
        }
        resumed = true;
        dimmer.touch(SystemClock.elapsedRealtime());
        // Without a change of focus no event follows.
        if (hasWindowFocus()) dimmer.back(SystemClock.elapsedRealtime());
        RelayService.decide(true);
        Trouble left = RelayService.trouble;
        // Coming back with the cause removed clears its message. Starting stays a person's choice.
        if (left != null && (left.fix == Trouble.Fix.PERMISSIONS ? hasWifiPermission() : left.fix == Trouble.Fix.WIFI_SETTINGS
                && WifiHandoffNetwork.read(this, RelaySettings.load(this).randomWifi) == WifiHandoff.Link.FREE)) RelayService.trouble = null;
        watch.run();
        clock.removeCallbacks(refresh);
        refresh.run();
    }

    @Override protected void onPause() {
        resumed = false;
        RelayService.decide(false);
        clock.removeCallbacks(checkWifi);
        clock.removeCallbacks(refresh);
        super.onPause();
    }

    @Override protected void onDestroy() {
        // The next instance follows the network. A restart that waits for Android still goes on.
        clock.removeCallbacks(watch);
        super.onDestroy();
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        closeSheet();
        scroll.scrollTo(0, 0);
    }

    @Override public void onWindowFocusChanged(boolean on) {
        super.onWindowFocusChanged(on);
        if (on) requests.appeared();
    }

    @Override public void onUserInteraction() { dimmer.touch(SystemClock.elapsedRealtime()); }

    // Drawing. The refresh loop calls this often, so unchanged parts stay in place.

    private void render() {
        RelayService r = RelayService.running;
        boolean ready = r != null && !r.address.isEmpty();
        if (r != null) launching = false;
        HomeState.Phase phase = HomeState.phase(r != null, ready, handoff.leaving(),
                handoff.pending() || launching || restarting);
        List<NetworkPolicy.Client> clients = ready ? r.clients() : Collections.emptyList();
        long left = ready ? r.remainingBytes() : -1;
        List<Trouble> troubles = ready ? HomeState.troubles(left == 0, r.checking(), r.offline(), r.discoveryFailed)
                : Collections.emptyList();
        boolean asked = requests.render(ready ? r : null, clients, troubles);
        dimmer.asked(asked, SystemClock.elapsedRealtime());
        boolean sharing = phase == HomeState.Phase.SHARING;
        home.setVisibility(asked ? View.GONE : View.VISIBLE);
        Trouble trouble = sharing ? troubles.isEmpty() ? null : troubles.get(0)
                : phase == HomeState.Phase.WIFI_SETTINGS ? wifiStep() : phase == HomeState.Phase.OFF ? RelayService.trouble : null;
        HomeState.Home words = HomeState.home(phase, trouble,
                r != null && r.recovered && HomeState.connectedDevices(clients).isEmpty(), sharing && r.limited(), korean);
        set(title, words.title);
        set(sentence, words.sentence);
        sentence.setVisibility(words.sentence.isEmpty() ? View.GONE : View.VISIBLE);
        busy.setVisibility(phase == HomeState.Phase.STARTING ? View.VISIBLE : View.GONE);
        live.setVisibility(sharing ? View.VISIBLE : View.GONE);
        renderStart(phase, words.fix);
        start.setVisibility(asked ? View.GONE : View.VISIBLE);
        dock.setVisibility(asked || start.getChildCount() > 0 ? View.VISIBLE : View.GONE);
        if (sharing) renderLive(r, clients, left);
        else {
            shownDevices = "";
            devices.removeAllViews();
            rows.clear();
            speeds.clear();
        }
        light(r, sharing && r.dims(), clients, troubles);
        // Android asks once by itself until sharing ends. After a no, the button stays.
        if (words.fix == Trouble.Fix.EXEMPT && !asked && resumed && hasWindowFocus() && !r.exemptionAsked) changeExemption();
    }

    /** One action per state, always at the bottom of the screen. */
    private void renderStart(HomeState.Phase phase, Trouble.Fix wanted) {
        // Android shows its permission dialog again after one refusal, then only in the app settings.
        Trouble.Fix fix = wanted == Trouble.Fix.PERMISSIONS && shouldShowRequestPermissionRationale(wifiPermission()) ? Trouble.Fix.RETRY : wanted;
        String key = phase + "/" + fix;
        if (key.equals(shownStart)) return;
        shownStart = key;
        start.removeAllViews();
        if (fix != Trouble.Fix.NONE) {
            Button b = primary(start, fix.label(korean), v -> act(phase, fix));
            if (low()) stretch(b);
        }
        if (phase == HomeState.Phase.STARTING || phase == HomeState.Phase.WIFI_SETTINGS) button(start, tr("Cancel", "취소"), v -> stop());
    }

    private void act(HomeState.Phase phase, Trouble.Fix fix) {
        switch (fix) {
            case WIFI_SETTINGS:
                if (phase == HomeState.Phase.WIFI_SETTINGS) openWifiSettings();
                else requestAccess();
                break;
            case PERMISSIONS: open(appDetails()); break;
            case SETTINGS:
                // The person has read what is wrong. The way back leads to Start sharing.
                boolean port = RelayService.trouble == Trouble.PORT;
                RelayService.trouble = null;
                openSettings(port);
                break;
            case ADD_DATA: addData(RelayService.running); break;
            case INTERNET: open(new Intent(Settings.Panel.ACTION_INTERNET_CONNECTIVITY), new Intent(Settings.ACTION_WIRELESS_SETTINGS)); break;
            case RESTART: restart(); break;
            case EXEMPT: changeExemption(); break;
            default: begin();
        }
    }

    private void addData(RelayService r) {
        if (r == null || r != RelayService.running || r.remainingBytes() < 0) return;
        Sheet sheet = new Sheet(tr("Add 1 GB to this session?", "이번 공유에 1 GB를 추가할까요?"));
        text(sheet.body, tr("Your carrier allowance stays the same.", "통신사 데이터는 늘어나지 않아요."), 16, ink, false, 12);
        sheet.primary(Trouble.Fix.ADD_DATA.label(korean), () -> {
            if (r == RelayService.running && r.remainingBytes() >= 0) r.addGB();
            render();
        });
        sheet.button(tr("Cancel", "취소"), null);
        sheet.show();
    }

    private void renderLive(RelayService r, List<NetworkPolicy.Client> clients, long left) {
        long all = r.totalBytes(), now = SystemClock.elapsedRealtime();
        boolean serves = !HomeState.connectedDevices(clients).isEmpty();
        flow.setVisibility(serves ? View.VISIBLE : View.GONE);
        if (serves) {
            long[] rate = r.rate();
            for (int way = 0; way < 2; way++) large(rates[way], size(rate[way]) + "/s");
            chart.show(r.flow());
        }
        internet.setVisibility(r.offline() ? View.GONE : View.VISIBLE); // The title says it.
        HomeState.Internet net = HomeState.internet(r.reply(), r.checked(), korean);
        set(netWord, net.word);
        netWord.setTextColor(net.problem ? getColor(R.color.alert) : ink);
        set(netValue, net.value);
        netValue.setVisibility(net.value.isEmpty() ? View.GONE : View.VISIBLE);
        usage.setVisibility(left <= 0 && all > 0 ? View.VISIBLE : View.GONE);
        set(total, size(all));
        // A used-up limit is the title, with the same action.
        limit.setVisibility(left > 0 ? View.VISIBLE : View.GONE);
        if (left > 0) set(used, tr(size(all) + " of " + size(all + left) + " used", size(all + left) + " 중 " + size(all) + " 사용"));
        // A used-up limit serves nobody new.
        add.setVisibility(left == 0 ? View.GONE : View.VISIBLE);
        boolean open = !r.checking() && !r.pass.isEmpty();
        for (int id : new int[]{android.R.id.button1, android.R.id.button2}) {
            findViewById(id).setEnabled(open);
            findViewById(id).setAlpha(open ? 1f : .4f);
        }

        List<NetworkPolicy.Client> shown = new ArrayList<>();
        StringBuilder key = new StringBuilder();
        for (NetworkPolicy.Client c : clients) if (!c.needsApproval()) {
            shown.add(c);
            speeds.computeIfAbsent(c.ip, ip -> new HomeState.Speed()).sample(c.rx, c.tx, now);
            key.append(c.ip).append('/').append(c.requestId).append('/').append(c.state).append(c.scope).append(c.mac).append(' ');
        }
        if (traffic != null) traffic.run();
        if (!key.toString().equals(shownDevices)) {
            shownDevices = key.toString();
            drawDevices(r, shown);
        }
        // The lines above are about all devices. With only one they say enough.
        boolean rates = HomeState.connectedDevices(clients).size() > 1;
        for (NetworkPolicy.Client c : shown) rows.get(c.ip).show(c, speeds.get(c.ip), rates, shown.size() > 1);
    }

    private void drawDevices(RelayService r, List<NetworkPolicy.Client> shown) {
        devices.removeAllViews();
        rows.clear();
        speeds.keySet().removeIf(ip -> shown.stream().noneMatch(c -> c.ip.equals(ip)));
        for (NetworkPolicy.Client c : shown)
            rows.put(c.ip, new DeviceRow(c, v -> device(r, c.ip)));
    }

    /** One device: its name, what it used in this session and what it moves right now. */
    private final class DeviceRow {
        private final LinearLayout line, second;
        private final TextView used, down, up;
        private final String name;

        DeviceRow(NetworkPolicy.Client c, View.OnClickListener action) {
            name = HomeState.name(c, korean);
            line = item(devices, name, "", action);
            line.setMinimumHeight(dp(64));
            second = row((LinearLayout) line.getChildAt(0), false, 5);
            String exception = HomeState.exception(c, korean);
            if (!exception.isEmpty()) {
                TextView v = value(second, muted);
                v.setText(exception);
                v.setTextSize(14);
                ((LinearLayout.LayoutParams) v.getLayoutParams()).leftMargin = 0;
            }
            used = value(second, muted);
            used.setTextSize(14);
            if (exception.isEmpty()) ((LinearLayout.LayoutParams) used.getLayoutParams()).leftMargin = 0;
            LinearLayout now = new LinearLayout(MainActivity.this);
            now.setOrientation(LinearLayout.VERTICAL);
            now.setGravity(Gravity.END);
            LinearLayout.LayoutParams place = new LinearLayout.LayoutParams(-2, -2);
            place.rightMargin = dp(4);
            line.addView(now, 1, place);
            down = rate(now, 0);
            up = rate(now, 5);
        }

        private TextView rate(LinearLayout box, int top) {
            TextView v = text(box, "", 14, ink, false, top);
            v.getLayoutParams().width = -2;
            steady(v);
            return v;
        }

        void show(NetworkPolicy.Client c, HomeState.Speed speed, boolean rates, boolean usage) {
            boolean blocked = c.state == NetworkPolicy.DENIED;
            set(used, !usage || blocked || c.rx + c.tx == 0 ? "" : size(c.rx + c.tx));
            // An empty line would push the name up.
            second.setVisibility(used.length() == 0 && HomeState.exception(c, korean).isEmpty() ? View.GONE : View.VISIBLE);
            set(down, !rates || blocked || speed.down() == 0 ? "" : "↓ " + size(speed.down()) + "/s");
            set(up, !rates || blocked || speed.up() == 0 ? "" : "↑ " + size(speed.up()) + "/s");
            String spoken = String.join(", ", name, HomeState.exception(c, korean), tr("Used ", "사용 ") + size(c.rx + c.tx),
                    tr("Download ", "받기 ") + size(speed.down()) + "/s", tr("Upload ", "보내기 ") + size(speed.up()) + "/s");
            line.setContentDescription(blocked ? name + ", " + HomeState.exception(c, korean) : spoken.replace(", , ", ", "));
        }
    }

    /** A large number with a smaller unit. */
    private void large(TextView v, String value) {
        if (value.contentEquals(v.getText())) return;
        SpannableString shown = new SpannableString(value);
        shown.setSpan(new RelativeSizeSpan(.55f), value.indexOf(' '), value.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        v.setText(shown);
    }

    private NetworkPolicy.Client find(RelayService r, String ip) {
        if (r == RelayService.running) for (NetworkPolicy.Client c : r.clients()) if (c.ip.equals(ip)) return c;
        return null;
    }

    /** Details and the controls for one device. */
    private void device(RelayService r, String ip) {
        NetworkPolicy.Client c = find(r, ip);
        if (c == null) { render(); return; }
        int generation = r.generation();
        boolean blocked = c.state == NetworkPolicy.DENIED, kept = c.mac != null && !c.temporary
                && new RememberedMacs(this).keys().contains(c.mac);
        Sheet sheet = new Sheet(HomeState.name(c, korean));
        String exception = HomeState.exception(c, korean);
        if (!exception.isEmpty()) text(sheet.body, exception, 16, muted, false, 8);
        selectable(fact(sheet.body, "IP", c.ip)[0]);
        if (c.mac != null) selectable(fact(sheet.body, tr("Device code", "기기 코드"), MacTrust.code(c.mac))[0]);
        if (!blocked) {
            TextView[] down = fact(sheet.body, tr("Down", "받음"), "", ""), up = fact(sheet.body, tr("Up", "보냄"), "", "");
            // The rates keep their place while nothing moves.
            traffic = () -> {
                NetworkPolicy.Client now = find(r, ip);
                HomeState.Speed speed = speeds.get(ip);
                if (now == null || speed == null) return;
                set(down[0], size(now.rx));
                set(down[1], speed.down() == 0 ? "" : size(speed.down()) + "/s");
                set(up[0], size(now.tx));
                set(up[1], speed.up() == 0 ? "" : size(speed.up()) + "/s");
            };
            traffic.run();
            sheet.window.setOnDismissListener(d -> traffic = null);
            item(sheet.body, tr("Connection record", "연결 기록"), "", v -> {
                Sheet record = new Sheet(tr("Connection record", "연결 기록"));
                for (String line : r.diagnostics(ip).split("[·\\n]")) text(record.body, line.trim(), 16, ink, false, 8);
                record.close();
                record.show();
            });
        }
        if (blocked && !r.checking()) sheet.primary(tr("Unblock", "차단 해제"), () -> {
            if (r == RelayService.running && r.unblock(generation, c)) show(tr("Retry on that device.", "그 기기에서 다시 시도하세요."));
            render();
        });
        if (!blocked && c.mac != null && !c.temporary && !kept && r.remainingBytes() != 0 && !r.checking())
            sheet.button(tr("Remember this Mac", "이 Mac 기억"), () -> remember(r, generation, c));
        if (!blocked) sheet.button(kept ? tr("Block and forget", "차단하고 잊기") : tr("Block", "차단"), () -> {
            if (r != RelayService.running || !r.authorize(generation, c, false))
                show(tr("The device changed. Check it again.", "기기 상태가 바뀌었어요. 다시 확인하세요."));
            render();
        });
        sheet.close();
        sheet.show();
    }

    /** One line of a device: what it is, then its values in columns. */
    private TextView[] fact(LinearLayout box, String label, String... values) {
        LinearLayout line = row(box, stacked(), stacked() ? 12 : 0);
        line.setMinimumHeight(dp(48));
        text(line, label, 16, muted, false, 0);
        TextView[] all = new TextView[values.length];
        for (int i = 0; i < values.length; i++) all[i] = text(line, values[i], 16, ink, false, 0);
        if (!stacked() && values.length == 1) ((LinearLayout.LayoutParams) all[0].getLayoutParams()).weight = 2;
        return all;
    }

    private void remember(RelayService r, int generation, NetworkPolicy.Client c) {
        Sheet sheet = new Sheet(tr("Remember this Mac?", "이 Mac을 기억할까요?"));
        RequestPanel.compare(this, sheet.body, tr("Device code", "기기 코드"), MacTrust.code(c.mac));
        RequestPanel.compare(this, sheet.body, "IP", c.ip);
        text(sheet.body, tr("Only if both match on the Mac. This phone then saves its public key fingerprint and allows it without asking.",
                "Mac에 나온 값과 둘 다 같을 때만 기억하세요. 이 휴대폰이 공개키 지문을 저장하고 다음부터 묻지 않고 승인해요."), 16, ink, false, 20);
        sheet.primary(tr("Remember and allow", "기억하고 승인"), () -> {
            if (r != RelayService.running || !r.remember(generation, c))
                show(tr("Check the device code and retry.", "기기 코드를 확인하고 다시 시도하세요."));
            render();
        });
        sheet.button(tr("Cancel", "취소"), null);
        sheet.show();
    }

    private void light(RelayService r, boolean wanted, List<NetworkPolicy.Client> clients, List<Trouble> troubles) {
        if (!wanted) {
            getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            return;
        }
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        long now = SystemClock.elapsedRealtime();
        dimmer.news(r.session(), clients, troubles, now);
        AccessibilityManager reader = getSystemService(AccessibilityManager.class);
        boolean read = reader != null && reader.isTouchExplorationEnabled();
        if (!resumed || read || !dimmer.due(now)) return;
        dimmer.touch(now);
        startActivity(new Intent(this, DimActivity.class));
    }
}
