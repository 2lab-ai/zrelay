package ai.twolab.relay;

import android.Manifest;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.ColorStateList;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.provider.Settings;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.WindowManager;
import android.view.accessibility.AccessibilityManager;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.Switch;
import android.widget.TextView;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** Home. Off shows one action. Sharing shows who is connected and how to add a device. */
public final class MainActivity extends RelayScreen {
    private static final int PERMISSION = 8, CONSENT = 9, ADD = 10;
    private final Handler clock = new Handler(Looper.getMainLooper());
    private RequestPanel requests;
    private LinearLayout troubleBox, hero, live, devices, start;
    private View heroMark, heroBusy;
    private TextView heroState, heroTitle, heroDetail, status, summary;
    private ProgressBar quota;
    private LinearLayout dimRow, dimNow, moreData;
    private Switch stayOn;
    private WifiHandoff handoff = new WifiHandoff();
    private WifiHandoff.Link blockedBy = WifiHandoff.Link.CONNECTED;
    private boolean resumed, launching, restarting, deaf;
    private String shownTroubles = "", shownDevices = "", shownStart = "";
    private final Map<String, HomeState.Speed> speeds = new HashMap<>();
    private final Map<String, LinearLayout> lines = new HashMap<>();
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
        text(head, "zRelay", 24, ink, true, 0);
        icon(head, R.drawable.ic_tune, tr("Settings", "설정"), v -> openSettings(false));

        requests = new RequestPanel(this, this::render, saved);
        troubleBox = row(content, true, 0);
        troubleBox.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);

        hero = row(content, true, 0);
        hero.setGravity(Gravity.CENTER);
        hero.setPadding(0, dp(16), 0, dp(16));
        heroMark = new Waves();
        hero.addView(heroMark, new LinearLayout.LayoutParams(dp(112), dp(84)));
        ProgressBar busy = new ProgressBar(this);
        busy.setIndeterminateTintList(ColorStateList.valueOf(ink));
        heroBusy = busy;
        hero.addView(busy, new LinearLayout.LayoutParams(dp(56), dp(56)));
        heroState = center(text(hero, "", 15, muted, true, 24));
        heroTitle = center(text(hero, "", 27, ink, true, 10));
        heroDetail = center(text(hero, "", 16, muted, false, 12));
        hero.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);

        live = row(content, true, 0);
        LinearLayout title = row(live, false, 8);
        LinearLayout words = row(title, true, 0);
        words.setLayoutParams(new LinearLayout.LayoutParams(0, -2, 1));
        status = text(words, "", 27, ink, true, 0);
        summary = text(words, "", 15, muted, false, 8);
        Waves on = new Waves();
        title.addView(on, new LinearLayout.LayoutParams(dp(60), dp(46)));
        quota = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
        quota.setMax(1000);
        quota.setProgressTintList(ColorStateList.valueOf(ink));
        quota.setProgressBackgroundTintList(ColorStateList.valueOf(muted));
        LinearLayout.LayoutParams bar = new LinearLayout.LayoutParams(-1, dp(16));
        bar.topMargin = dp(10);
        live.addView(quota, bar);
        devices = list(live, 18);
        dimRow = block(live, surface, 14);
        dimRow.setPadding(dp(16), dp(6), dp(16), dp(10));
        stayOn = stayOn(dimRow, 0);
        stayOn.setOnCheckedChangeListener((v, checked) -> keepScreenOn(checked));
        text(live, tr("Add a device", "기기 추가"), 18, ink, true, 26);
        LinearLayout tiles = row(live, stacked(), 12);
        tile(tiles, R.drawable.ic_laptop, tr("Laptop", "노트북"), false);
        tile(tiles, R.drawable.ic_phone, tr("Other phone", "다른 휴대폰"), true);
        LinearLayout more = list(live, 16);
        moreData = row(more, true, 0);
        item(moreData, 0, tr("Add 1 GB", "1 GB 추가"), tr("For this session only", "이번 공유에만 적용돼요"), v -> addData(RelayService.running));
        divider(moreData);
        item(more, 0, tr("Wi-Fi password and addresses", "Wi-Fi 암호와 주소"), "",
                v -> startActivity(new Intent(this, DetailsActivity.class)));
        dimNow = row(more, true, 0);
        divider(dimNow);
        item(dimNow, 0, tr("Dim the screen now", "지금 화면 어둡게"), "", v -> dimScreen());
        ((LinearLayout.LayoutParams) button(live, tr("Stop sharing", "공유 종료"), soft, ink, v -> stop())
                .getLayoutParams()).topMargin = dp(16);
        start = row(dock, !low(), 0);
    }

    // The symbol is for the eye. A screen reader hears the words only.
    private static void state(TextView v, String symbol, String words) {
        set(v, symbol.isEmpty() ? words : symbol + "  " + words);
        v.setContentDescription(words);
    }

    private TextView center(TextView v) {
        v.setGravity(Gravity.CENTER_HORIZONTAL);
        // Even lines, so a centered sentence never leaves one word alone.
        v.setBreakStrategy(android.text.Layout.BREAK_STRATEGY_BALANCED);
        return v;
    }

    private void tile(LinearLayout parent, int drawable, String name, boolean phone) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        boolean stacked = parent.getOrientation() == LinearLayout.VERTICAL;
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(stacked ? -1 : 0, stacked ? -2 : -1, stacked ? 0 : 1);
        if (parent.getChildCount() > 0) if (stacked) p.topMargin = dp(12); else p.leftMargin = dp(12);
        parent.addView(box, p);
        box.setPadding(dp(16), dp(18), dp(12), dp(18));
        box.setBackground(new android.graphics.drawable.RippleDrawable(
                ColorStateList.valueOf(0x40ffffff), bg(ink, 16), null));
        icon(box, drawable, null, null).setImageTintList(ColorStateList.valueOf(paper));
        text(box, name, 17, paper, true, 14).setAccessibilityHeading(false);
        box.setTag(text(box, "", 14, paper, false, 4));
        box.setOnClickListener(v -> addDevice(phone));
        asButton(box);
        box.setId(phone ? android.R.id.button2 : android.R.id.button1);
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
            show(blockedBy == WifiHandoff.Link.OFF
                    ? tr("Turn Wi-Fi on. zRelay then continues by itself.", "Wi-Fi를 켜세요. zRelay가 이어서 시작해요.")
                    : tr("Tap the connected network, then Disconnect. zRelay then continues by itself.",
                            "연결된 네트워크를 누르고 ‘연결 해제’를 누르세요. zRelay가 이어서 시작해요."));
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
                    show(tr("Disconnected. Go back to zRelay to continue.", "연결을 해제했어요. zRelay로 돌아오면 이어서 시작해요."));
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
        if (!on) return;
        dimmer.back(SystemClock.elapsedRealtime());
        requests.appeared();
    }

    @Override public void onUserInteraction() { dimmer.touch(SystemClock.elapsedRealtime()); }

    // A person tapped the dark screen or answered a request, not the button that now shows in the same place.
    @Override public boolean dispatchTouchEvent(MotionEvent e) {
        if (e.getActionMasked() == MotionEvent.ACTION_DOWN) deaf = dimmer.settling(SystemClock.elapsedRealtime());
        return deaf || super.dispatchTouchEvent(e);
    }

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
        live.setVisibility(sharing ? View.VISIBLE : View.GONE);
        hero.setVisibility(sharing ? View.GONE : View.VISIBLE);
        LinearLayout.LayoutParams room = (LinearLayout.LayoutParams) hero.getLayoutParams();
        if (room.weight != 1) {
            room.weight = 1;
            hero.setLayoutParams(room);
        }
        renderTroubles(r, troubles);
        renderStart(phase);
        dock.setVisibility(asked || !sharing ? View.VISIBLE : View.GONE);
        if (sharing) renderLive(r, clients, left);
        else {
            shownDevices = "";
            speeds.clear();
            renderHero(phase, r);
        }
        light(r, sharing && r.dims(), clients, troubles);
    }

    private void renderHero(HomeState.Phase phase, RelayService r) {
        boolean busy = phase == HomeState.Phase.STARTING;
        Trouble trouble = phase == HomeState.Phase.WIFI_SETTINGS ? wifiStep() : phase == HomeState.Phase.OFF ? RelayService.trouble : null;
        heroBusy.setVisibility(busy ? View.VISIBLE : View.GONE);
        heroMark.setVisibility(busy ? View.GONE : View.VISIBLE);
        ((Waves) heroMark).alert(trouble != null);
        if (busy) {
            state(heroState, "◌", tr("Starting", "시작하는 중"));
            set(heroTitle, r != null && !r.message.isEmpty() ? r.message : restarting
                    ? tr("Restarting sharing", "공유를 다시 시작하고 있어요") : tr("Checking Wi-Fi", "Wi-Fi를 확인하고 있어요"));
            set(heroDetail, tr("This takes a few seconds.", "몇 초 걸려요."));
        } else if (trouble != null) {
            state(heroState, "", trouble.hop.name(korean));
            set(heroTitle, trouble.title(korean));
            set(heroDetail, trouble.detail(korean));
        } else {
            state(heroState, "○", tr("Sharing is off", "공유 꺼짐"));
            set(heroTitle, tr("Share this phone’s internet", "휴대폰 인터넷을 나눠 쓰세요"));
            set(heroDetail, tr("Opens a private Wi-Fi. Only devices you allow get online.",
                    "전용 Wi-Fi를 열어요. 승인한 기기만 인터넷을 써요."));
        }
    }

    /** One primary action per state, always at the bottom of the screen. */
    private void renderStart(HomeState.Phase phase) {
        Trouble trouble = phase == HomeState.Phase.OFF ? RelayService.trouble : null;
        // Android shows its permission dialog again after one refusal, then only in the app settings.
        boolean askAgain = trouble != null && trouble.fix == Trouble.Fix.PERMISSIONS && shouldShowRequestPermissionRationale(wifiPermission());
        String key = phase + "/" + trouble + "/" + handoff.pending() + "/" + askAgain;
        if (key.equals(shownStart)) return;
        shownStart = key;
        start.removeAllViews();
        start.setVisibility(phase == HomeState.Phase.SHARING ? View.GONE : View.VISIBLE);
        Trouble.Fix fix = trouble == null || trouble.fix == Trouble.Fix.NONE ? Trouble.Fix.START : trouble.fix;
        switch (phase) {
            case SHARING: return;
            case STARTING: break;
            case WIFI_SETTINGS: main(Trouble.Fix.WIFI_SETTINGS.label(korean), v -> openWifiSettings()); break;
            default:
                switch (fix) {
                    case WIFI_SETTINGS: main(fix.label(korean), v -> requestAccess()); break;
                    case PERMISSIONS:
                        if (askAgain) main(Trouble.Fix.RETRY.label(korean), v -> begin());
                        else main(fix.label(korean), v -> open(appDetails()));
                        break;
                    case SETTINGS: main(fix.label(korean), v -> openSettings(trouble == Trouble.PORT)); break;
                    default: main(fix.label(korean), v -> begin());
                }
        }
        if (phase != HomeState.Phase.OFF) button(start, tr("Cancel", "취소"), soft, ink, v -> stop());
        else if (askAgain) button(start, fix.label(korean), soft, ink, v -> open(appDetails()));
        else if (fix == Trouble.Fix.SETTINGS || fix == Trouble.Fix.PERMISSIONS)
            button(start, Trouble.Fix.RETRY.label(korean), soft, ink, v -> begin());
    }

    private void main(String label, View.OnClickListener action) {
        Button b = button(start, label, ink, surface, action);
        b.setTextSize(18);
        b.setMinimumHeight(dp(60));
        if (low()) {
            LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) b.getLayoutParams();
            p.width = 0;
            p.weight = 1;
        }
    }

    private void renderTroubles(RelayService r, List<Trouble> troubles) {
        boolean leads = HomeState.top(requests.showing(), troubles) == HomeState.Top.TROUBLE;
        String key = troubles + "/" + leads;
        if (key.equals(shownTroubles)) return;
        shownTroubles = key;
        troubleBox.removeAllViews();
        for (Trouble trouble : troubles) {
            boolean first = leads && trouble == troubles.get(0);
            LinearLayout box = block(troubleBox, surface, first ? 2 : 12);
            ((android.graphics.drawable.GradientDrawable) box.getBackground()).setStroke(dp(2), ink);
            LinearLayout top = row(box, false, 0);
            icon(top, R.drawable.ic_alert, null, null);
            ((LinearLayout.LayoutParams) text(top, trouble.hop.name(korean), 15, ink, true, 0).getLayoutParams()).leftMargin = dp(10);
            text(box, trouble.title(korean), 21, ink, true, 12);
            text(box, trouble.detail(korean), 15, muted, false, 8);
            if (trouble.fix != Trouble.Fix.NONE)
                ((LinearLayout.LayoutParams) button(box, trouble.fix.label(korean), first ? ink : soft, first ? surface : ink,
                        v -> repair(r, trouble)).getLayoutParams()).topMargin = dp(16);
        }
    }

    private void repair(RelayService r, Trouble trouble) {
        switch (trouble.fix) {
            case ADD_DATA: addData(r); break;
            case INTERNET:
                open(new Intent(Settings.Panel.ACTION_INTERNET_CONNECTIVITY), new Intent(Settings.ACTION_WIRELESS_SETTINGS));
                break;
            case RESTART: restart(); break;
            default: break;
        }
    }

    private void addData(RelayService r) {
        if (r == null || r != RelayService.running || r.remainingBytes() < 0) return;
        Sheet sheet = new Sheet(tr("Add 1 GB to this session?", "이번 공유에 1 GB를 추가할까요?"));
        text(sheet.body, tr("This raises the app limit for this session only. Your carrier allowance stays the same. The next session uses your saved limit.",
                "이번 공유에서 앱이 허용하는 한도만 늘어나요. 통신사 데이터는 늘어나지 않아요. 다음 공유에는 저장한 한도를 적용해요."), 15, ink, false, 12);
        sheet.button(tr("Add 1 GB", "1 GB 추가"), true, () -> {
            if (r == RelayService.running && r.remainingBytes() >= 0) r.addGB();
            render();
        });
        sheet.button(tr("Cancel", "취소"), false, null);
        sheet.show();
    }

    private void renderLive(RelayService r, List<NetworkPolicy.Client> clients, long left) {
        long total = r.totalBytes(), now = SystemClock.elapsedRealtime();
        int connected = HomeState.connected(clients);
        if (left == 0) state(status, "‖", tr("Paused", "일시정지"));
        else if (r.checking()) state(status, "◌", tr("Checking", "확인 중"));
        else if (r.offline()) state(status, "△", tr("No internet", "인터넷 없음"));
        else state(status, "●", tr("Sharing", "공유 중"));
        String used = left < 0 ? size(total) + tr(" used", " 사용") : size(total) + tr(" of ", " / ") + size(total + left);
        set(summary, r.routeLabel() + "  ·  " + used + "\n" + (connected == 0
                ? r.recovered ? tr("Wi-Fi came back. Approve your devices again.", "Wi-Fi가 다시 열렸어요. 기기를 다시 승인하세요.")
                        : tr("No device connected yet", "아직 연결된 기기가 없어요")
                : connected == 1 ? tr("1 device connected", "기기 1대 연결됨")
                : tr(connected + " devices connected", "기기 " + connected + "대 연결됨")));
        quota.setVisibility(left < 0 ? View.GONE : View.VISIBLE);
        if (left >= 0) {
            quota.setProgress((int) (1000d * total / Math.max(1L, total + left)));
            quota.setContentDescription(tr("Data limit: ", "데이터 한도: ") + used);
        }
        boolean full = r.options.allApps(), open = left != 0 && !r.checking() && !r.pass.isEmpty();
        for (int id : new int[]{android.R.id.button1, android.R.id.button2}) {
            View tile = findViewById(id);
            set((TextView) tile.getTag(), id == android.R.id.button1 && full ? tr("Every app", "모든 앱 사용") : tr("Web only", "웹만 사용"));
            tile.setEnabled(open);
            tile.setAlpha(open ? 1f : .4f);
        }
        // An active choice keeps the phone unlocked, so its switch stays in view until it is off.
        dimRow.setVisibility(r.dims() || HomeState.everyApp(clients) ? View.VISIBLE : View.GONE);
        if (stayOn.isChecked() != r.dims()) stayOn.setChecked(r.dims()); // A drag of the switch goes on undisturbed.
        dimNow.setVisibility(r.dims() ? View.VISIBLE : View.GONE);
        // A used-up limit has its own card with the same action.
        moreData.setVisibility(left > 0 ? View.VISIBLE : View.GONE);

        List<NetworkPolicy.Client> shown = new ArrayList<>();
        StringBuilder key = new StringBuilder();
        for (NetworkPolicy.Client c : clients) if (!c.needsApproval()) {
            shown.add(c);
            key.append(c.ip).append('/').append(c.requestId).append('/').append(c.state).append(c.scope).append(c.mac).append(' ');
        }
        if (!key.toString().equals(shownDevices)) {
            shownDevices = key.toString();
            devices.removeAllViews();
            lines.clear();
            devices.setVisibility(shown.isEmpty() ? View.GONE : View.VISIBLE);
            for (NetworkPolicy.Client c : shown) {
                if (devices.getChildCount() > 0) divider(devices);
                boolean blocked = c.state == NetworkPolicy.DENIED;
                lines.put(c.ip, item(devices, blocked ? R.drawable.ic_block : c.scope == NetworkPolicy.Scope.FULL
                        ? R.drawable.ic_laptop : R.drawable.ic_phone, RequestPanel.name(c, korean), "", v -> device(r, c.ip)));
            }
        }
        for (NetworkPolicy.Client c : shown) {
            HomeState.Speed speed = speeds.computeIfAbsent(c.ip, ip -> new HomeState.Speed());
            speed.sample(c.rx, c.tx, now);
            LinearLayout line = lines.get(c.ip);
            if (line != null) detail(line, c.state == NetworkPolicy.DENIED ? tr("Blocked", "차단됨")
                    : "↓ " + size(speed.down()) + "/s   ↑ " + size(speed.up()) + "/s\n" + size(c.rx + c.tx) + tr(" used", " 사용")
                            + (c.scope == NetworkPolicy.Scope.WEB ? tr("  ·  Web only", "  ·  웹 전용") : tr("  ·  Every app", "  ·  모든 앱")));
        }
        speeds.keySet().retainAll(lines.keySet());
    }

    /** Details and the controls for one device. The values refresh each time it opens. */
    private void device(RelayService r, String ip) {
        NetworkPolicy.Client found = null;
        if (r == RelayService.running) for (NetworkPolicy.Client c : r.clients()) if (c.ip.equals(ip)) found = c;
        if (found == null) { render(); return; }
        NetworkPolicy.Client c = found;
        int generation = r.generation();
        boolean blocked = c.state == NetworkPolicy.DENIED, kept = c.mac != null && !c.temporary
                && new RememberedMacs(this).keys().contains(c.mac);
        Sheet sheet = new Sheet(RequestPanel.name(c, korean));
        text(sheet.body, blocked ? tr("Blocked", "차단됨") : c.scope == NetworkPolicy.Scope.WEB
                ? tr("Connected  ·  Web only", "연결됨  ·  웹 전용") : tr("Connected  ·  Every app", "연결됨  ·  모든 앱"), 15, ink, true, 10);
        StringBuilder facts = new StringBuilder("IP  ").append(c.ip);
        if (c.mac != null) facts.append('\n').append(tr("Device code  ", "기기 코드  ")).append(MacTrust.code(c.mac));
        facts.append('\n').append(tr("Down  ", "받음  ")).append(size(c.rx)).append(tr("   Up  ", "   보냄  ")).append(size(c.tx));
        if (!blocked) facts.append('\n').append(r.diagnostics(ip));
        selectable(text(sheet.body, facts.toString(), 15, muted, false, 10));
        if (kept) text(sheet.body, tr("Blocking also forgets this Mac.", "차단하면 기억한 Mac에서도 지워져요."), 15, ink, false, 12);
        if (blocked && !r.checking()) sheet.button(tr("Unblock", "차단 해제"), true, () -> {
            if (r == RelayService.running && r.unblock(generation, c))
                show(tr("Retry on that device, then check the new request here.", "그 기기에서 다시 시도한 뒤 여기서 새 요청을 확인하세요."));
            render();
        });
        if (!blocked && c.mac != null && !c.temporary && !kept && r.remainingBytes() != 0 && !r.checking())
            sheet.button(tr("Remember this Mac", "이 Mac 기억"), true, () -> remember(r, generation, c));
        if (!blocked) sheet.button(tr("Block", "차단"), false, () -> {
            if (r != RelayService.running || !r.authorize(generation, c, false))
                show(tr("The device changed. Check it again.", "기기 상태가 바뀌었어요. 다시 확인하세요."));
            render();
        });
        sheet.button(tr("Close", "닫기"), false, null);
        sheet.show();
    }

    private void remember(RelayService r, int generation, NetworkPolicy.Client c) {
        Sheet sheet = new Sheet(tr("Match the Mac device code", "Mac 기기 코드를 대조하세요"));
        text(sheet.body, MacTrust.code(c.mac) + "\n" + c.ip, 21, ink, true, 14);
        text(sheet.body, tr("Check both values in Connect on your Mac. If they match, this phone saves the Mac’s public key fingerprint. That Mac then connects without another phone approval.",
                "Mac의 Connect에 나온 값과 모두 같을 때만 기억하세요. 휴대폰에 Mac의 공개키 지문을 저장하고 다음부터 승인 없이 연결해요."), 15, ink, false, 12);
        sheet.button(tr("Remember and allow", "기억하고 승인"), true, () -> {
            if (r != RelayService.running || !r.remember(generation, c))
                show(tr("Check the device code and retry.", "기기 코드를 확인하고 다시 시도하세요."));
            render();
        });
        sheet.button(tr("Cancel", "취소"), false, null);
        sheet.show();
    }

    // Keep the screen on, dimmed.

    /** The refresh sets the switch too. Only a person can make it differ from the session. */
    private void keepScreenOn(boolean on) {
        RelayService r = RelayService.running;
        if (r == null || r.dims() == on) return;
        RelaySettings.saveDim(this, on);
        r.apply(RelaySettings.load(this));
        render();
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
        if (resumed && !read && dimmer.due(now)) dimScreen();
    }

    private void dimScreen() {
        dimmer.touch(SystemClock.elapsedRealtime());
        startActivity(new Intent(this, DimActivity.class));
    }

    /** The radio mark. It turns into a warning sign when something needs attention. */
    private final class Waves extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private boolean alert;

        Waves() {
            super(MainActivity.this);
            setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
        }

        void alert(boolean on) {
            if (alert == on) return;
            alert = on;
            invalidate();
        }

        @Override protected void onDraw(Canvas canvas) {
            float w = getWidth(), h = getHeight(), unit = h / 10f, x = w / 2f;
            paint.setColor(ink);
            paint.setStrokeCap(Paint.Cap.ROUND);
            paint.setStrokeJoin(Paint.Join.ROUND);
            paint.setStrokeWidth(unit * .8f);
            paint.setStyle(Paint.Style.STROKE);
            if (alert) {
                android.graphics.Path sign = new android.graphics.Path();
                sign.moveTo(x, unit);
                sign.lineTo(x + unit * 5, h - unit);
                sign.lineTo(x - unit * 5, h - unit);
                sign.close();
                canvas.drawPath(sign, paint);
                canvas.drawLine(x, unit * 4, x, unit * 6, paint);
                paint.setStyle(Paint.Style.FILL);
                canvas.drawCircle(x, unit * 7.5f, unit * .5f, paint);
                return;
            }
            float y = h - unit * 1.2f;
            for (int i = 1; i <= 3; i++) {
                float radius = unit * 2.6f * i;
                canvas.drawArc(x - radius, y - radius, x + radius, y + radius, 225, 90, false, paint);
            }
            paint.setStyle(Paint.Style.FILL);
            canvas.drawCircle(x, y, unit * .9f, paint);
        }
    }
}
