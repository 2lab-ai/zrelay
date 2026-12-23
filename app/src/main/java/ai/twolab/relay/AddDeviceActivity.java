package ai.twolab.relay;

import android.content.Intent;
import android.content.res.ColorStateList;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;
import java.util.Arrays;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/** Join, ask, connect. The screen follows the device and never grants access by itself. */
public final class AddDeviceActivity extends RelayScreen {
    static final String PHONE = "ai.twolab.relay.PHONE";
    static final int RESTART = RESULT_FIRST_USER;
    // The other device needs both hands. The code stays on the screen for a few minutes.
    private static final long STAY_ON = 5 * 60_000L;
    private final Handler clock = new Handler(Looper.getMainLooper());
    // The devices that were connected when this screen opened. Any other one can be the device being added.
    private final Set<String> before = new HashSet<>();
    private boolean phone, resumed, proxyStep, iphone;
    private int generation, joined = -1, joinedBefore = -1;
    private long session;
    private String identity = "", drawn = "";
    private RequestPanel requests;
    private LinearLayout stage, body, actions;
    private TextView stageText;
    private ProgressBar stageBusy;
    private ImageView stageMark;
    private QrView qr;
    private Sheet codeSheet;
    private final Runnable refresh = new Runnable() {
        @Override public void run() {
            render();
            clock.postDelayed(this, 500);
        }
    };
    private final Runnable count = new Runnable() {
        @Override public void run() {
            RelayService r = RelayService.running;
            if (r != null) r.joined(n -> {
                if (joinedBefore < 0) joinedBefore = n;
                joined = n;
            });
            clock.postDelayed(this, 2000);
        }
    };

    static boolean ready(RelayService r) {
        return r != null && RelayService.running == r && !r.address.isEmpty() && !r.ssid.isEmpty() && !r.pass.isEmpty();
    }

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        // Every state of this screen can show the Wi-Fi password as a QR code.
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE | WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        clock.postDelayed(() -> getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON), STAY_ON);
        phone = getIntent().getBooleanExtra(PHONE, false);
        RelayService r = RelayService.running;
        if (!ready(r)) { finish(); return; }
        generation = r.generation();
        session = r.session();
        String[] kept = saved == null ? null : saved.getStringArray("before");
        // A rotation goes on with the same device. In another session the steps begin again.
        if (kept != null && saved.getLong("session") == session) {
            before.addAll(Arrays.asList(kept));
            joinedBefore = saved.getInt("joined", -1);
            proxyStep = saved.getBoolean("proxy");
            iphone = saved.getBoolean("iphone");
        } else before.addAll(HomeState.connectedDevices(r.clients()));
        heading(phone ? tr("Add another phone", "다른 휴대폰 추가") : tr("Add a laptop", "노트북 추가"));
        requests = new RequestPanel(this, this::render, saved);
        stage = row(content, false, 2);
        stage.setPadding(dp(16), dp(14), dp(16), dp(14));
        stage.setBackground(bg(soft, 14));
        stage.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        stageBusy = new ProgressBar(this);
        stageBusy.setIndeterminateTintList(ColorStateList.valueOf(ink));
        stage.addView(stageBusy, new LinearLayout.LayoutParams(dp(22), dp(22)));
        stageMark = icon(stage, R.drawable.ic_check, null, null);
        stageText = text(stage, "", 16, ink, true, 0);
        ((LinearLayout.LayoutParams) stageText.getLayoutParams()).leftMargin = dp(12);
        body = row(content, true, 0);
        actions = row(dock, true, 0);
    }

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        if (requests == null) return;
        requests.save(state);
        state.putLong("session", session);
        state.putStringArray("before", before.toArray(new String[0]));
        state.putInt("joined", joinedBefore);
        state.putBoolean("proxy", proxyStep);
        state.putBoolean("iphone", iphone);
    }

    @Override protected void onResume() {
        super.onResume();
        resumed = true;
        RelayService.decide(true);
        clock.removeCallbacks(refresh);
        clock.removeCallbacks(count);
        count.run();
        refresh.run();
    }

    @Override public void onWindowFocusChanged(boolean on) {
        super.onWindowFocusChanged(on);
        if (on && requests != null) requests.appeared();
    }

    @Override protected void onPause() {
        resumed = false;
        RelayService.decide(false);
        if (codeSheet != null) codeSheet.window.dismiss();
        clock.removeCallbacks(refresh);
        clock.removeCallbacks(count);
        super.onPause();
    }

    @Override protected void onDestroy() {
        clock.removeCallbacksAndMessages(null);
        if (qr != null) qr.clear();
        super.onDestroy();
    }

    private void render() {
        RelayService r = RelayService.running;
        // The code belongs to one session. Never leave an old one on the screen.
        if (!ready(r) || r.generation() != generation || r.remainingBytes() == 0) {
            finish();
            return;
        }
        List<NetworkPolicy.Client> clients = r.clients();
        List<Trouble> troubles = HomeState.troubles(false, r.checking(), r.offline(), r.discoveryFailed);
        boolean allApps = r.options.allApps();
        HomeState.Stage now = HomeState.stage(clients, before, phone, allApps, joined, joinedBefore);
        NetworkPolicy.Client added = HomeState.added(clients, before, phone, allApps);
        boolean asked = requests.render(r, clients, troubles);
        if (now == HomeState.Stage.ASKING && codeSheet != null) codeSheet.window.dismiss();
        stage.setVisibility(asked ? View.GONE : View.VISIBLE);
        boolean done = added != null, offline = r.offline();
        stageBusy.setVisibility(done || offline ? View.GONE : View.VISIBLE);
        stageMark.setVisibility(done || offline ? View.VISIBLE : View.GONE);
        stageMark.setImageResource(offline ? R.drawable.ic_alert : R.drawable.ic_check);
        set(stageText, offline ? Trouble.NO_INTERNET.title(korean) : r.checking() ? Trouble.CHECKING.title(korean)
                : done ? tr("Connected", "연결됨")
                // Android counts the devices on the Wi-Fi but does not say which one joined.
                : now == HomeState.Stage.JOINED ? phone ? proxyStep
                        ? tr("A device joined the Wi-Fi. Waiting for its first website.", "기기가 Wi-Fi에 연결됨. 첫 웹사이트를 기다리는 중")
                        : tr("A device joined the Wi-Fi. If it is the other phone, tap Next.", "기기가 Wi-Fi에 연결됨. 다른 휴대폰이면 ‘다음’을 누르세요.")
                        : tr("A device joined the Wi-Fi. Open zRelay on the laptop.", "기기가 Wi-Fi에 연결됨. 노트북에서 zRelay를 여세요")
                : phone ? tr("Waiting for the other phone", "다른 휴대폰을 기다리는 중") : tr("Waiting for the laptop", "노트북을 기다리는 중"));
        String next = WifiJoinQr.identity(r.options.discovery, r.discoveryReady, r.fullFingerprint);
        String key = (done ? added.ip + added.requestId : "") + "/" + offline + "/" + proxyStep + "/" + iphone + "/" + next + "/" + r.discoveryFailed
                + "/" + (r.approvalCode() != null) + "/" + laterFull();
        if (!key.equals(drawn)) {
            drawn = key;
            identity = next;
            draw(r, added, offline);
        }
        actions.setVisibility(asked ? View.GONE : View.VISIBLE);
        dock.setVisibility(asked || actions.getChildCount() > 0 ? View.VISIBLE : View.GONE);
    }

    /** The saved choice. It can differ from the running session, which keeps its own. */
    private boolean laterFull() { return RelaySettings.load(this).allApps(); }

    private void draw(RelayService r, NetworkPolicy.Client added, boolean offline) {
        if (qr != null) qr.clear();
        qr = null;
        body.removeAllViews();
        actions.removeAllViews();
        if (added != null) drawDone(r, added, offline);
        else if (!phone) drawLaptop(r);
        else drawPhone(r);
    }

    private void drawDone(RelayService r, NetworkPolicy.Client added, boolean offline) {
        text(body, offline ? tr("It is connected and waits for the internet", "연결됐고 인터넷을 기다려요") : phone ? tr("It can use the web now", "이제 웹을 쓸 수 있어요") : r.options.allApps()
                ? tr("Every app on it can go online now", "이제 모든 앱이 인터넷을 써요") : tr("It can use the web now", "이제 웹을 쓸 수 있어요"),
                24, ink, true, 24);
        // A remembered Mac connects without a tap, so the screen says which device this is.
        text(body, RequestPanel.name(added, korean) + "  ·  " + added.ip, 16, ink, false, 12);
        text(body, offline ? Trouble.NO_INTERNET.detail(korean) : phone ? tr("Apps that ignore the Wi-Fi proxy stay offline. Set the proxy back to None when you finish.",
                        "Wi-Fi 프록시를 따르지 않는 앱은 인터넷이 안 돼요. 다 쓰면 프록시를 ‘없음’으로 되돌리세요.")
                : tr("If the laptop asks for an administrator password, allow it there. It changes routes only while connected.",
                        "노트북에서 관리자 암호를 물으면 허용하세요. 연결된 동안에만 네트워크 경로를 바꿔요."), 16, muted, false, 12);
        button(actions, tr("Done", "완료"), ink, surface, v -> finish());
        // Not in the dock, where the second tap of a double tap on Allow would land.
        item(list(body, 24), 0, phone ? tr("Add one more phone", "휴대폰 하나 더 추가") : tr("Add one more laptop", "노트북 하나 더 추가"), "", v -> {
            before.addAll(HomeState.connectedDevices(r.clients()));
            joinedBefore = joined;
            proxyStep = false;
            scroll.scrollTo(0, 0);
            render();
        });
    }

    private void showQr(String payload, String label, int side) {
        qr = new QrView(this, side, label);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-2, -2);
        p.gravity = Gravity.CENTER_HORIZONTAL;
        p.topMargin = dp(16);
        if (qr.encode(payload)) body.addView(qr, p);
        else text(body, tr("This name or password does not fit a QR code. Use Wi-Fi password and addresses.",
                "이름이나 암호를 QR에 담을 수 없어요. ‘Wi-Fi 암호와 주소’를 쓰세요."), 15, ink, true, 16);
    }

    private void step(int number, String words) {
        LinearLayout line = row(body, false, number == 1 ? 20 : 14);
        line.setGravity(Gravity.TOP);
        TextView n = new TextView(this);
        n.setText(String.valueOf(number));
        n.setTextSize(TypedValue.COMPLEX_UNIT_DIP, 15);
        n.setGravity(Gravity.CENTER);
        n.setTextColor(paper);
        n.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        n.setBackground(bg(ink, 13));
        line.addView(n, new LinearLayout.LayoutParams(dp(26), dp(26)));
        LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) text(line, words, 16, ink, false, 3).getLayoutParams();
        p.leftMargin = dp(12);
    }

    private void drawLaptop(RelayService r) {
        if (identity != null) drawScan(r);
        else {
            text(body, r.discoveryFailed ? Trouble.DISCOVERY.title(korean) : tr("Preparing the code…", "코드를 준비하고 있어요…"), 21, ink, true, 24);
            if (r.discoveryFailed) {
                text(body, Trouble.DISCOVERY.detail(korean), 16, muted, false, 10);
                button(actions, Trouble.DISCOVERY.fix.label(korean), ink, surface, v -> {
                    setResult(RESTART);
                    finish();
                });
            }
        }
        LinearLayout more = list(body, 18);
        item(more, 0, tr("Windows, Linux or no camera", "Windows · Linux · 카메라 없음"), tr("Join with the Wi-Fi password", "Wi-Fi 암호로 연결"),
                v -> startActivity(new Intent(this, DetailsActivity.class)));
        divider(more);
        item(more, 0, tr("Get zRelay for the laptop", "노트북에 zRelay 설치"), tr("Download it from this phone", "이 휴대폰에서 바로 받기"),
                v -> startActivity(new Intent(this, DetailsActivity.class).putExtra(DetailsActivity.SHOW, DetailsActivity.DOWNLOAD)));
        if (r.approvalCode() != null) {
            divider(more);
            item(more, 0, tr("Show six-digit code", "6자리 코드 보기"), tr("Only if the Mac asks for it", "Mac에서 물을 때만 필요해요"), v -> showCode(r));
        }
        if (!r.options.allApps()) {
            divider(more);
            if (laterFull()) item(more, R.drawable.ic_check, tr("Every app from the next time you share", "다음 공유부터 모든 앱 사용"),
                    tr("Stop sharing and start again to use it now.", "지금 쓰려면 공유를 종료하고 다시 시작하세요."), null);
            else item(more, 0, tr("Let every app on the laptop go online", "노트북의 모든 앱에서 쓰기"),
                    tr("Now only the web works. Applies next time you share.", "지금은 웹만 돼요. 다음 공유부터 적용돼요."), v -> {
                        RelaySettings.setAllApps(this, true);
                        render();
                    });
        }
    }

    private void drawScan(RelayService r) {
        showQr(WifiJoinQr.payload(r.ssid, r.pass, identity), tr("Wi-Fi QR code for the laptop", "노트북용 Wi-Fi QR 코드"), 270);
        step(1, tr("On the Mac, open zRelay and choose Scan Wi-Fi QR code.", "Mac에서 zRelay를 열고 ‘Wi-Fi QR 코드 스캔’을 누르세요."));
        step(2, tr("Hold this code up to the Mac’s camera.", "이 코드를 Mac 카메라에 비추세요."));
        step(3, r.options.allApps() ? tr("Tap Allow once here when the Mac asks.", "Mac의 요청이 뜨면 여기서 ‘한 번 승인’을 누르세요.")
                : tr("Tap Allow web here when the laptop asks.", "노트북의 요청이 뜨면 여기서 ‘웹 승인’을 누르세요."));
        text(body, tr("The code holds the Wi-Fi password. Show it only to a device you trust.",
                "코드에 Wi-Fi 암호가 들어 있어요. 믿는 기기에만 보여 주세요."), 14, muted, false, 18);
    }

    private void drawPhone(RelayService r) {
        LinearLayout tabs = row(body, false, 12);
        tab(tabs, tr("1  Join the Wi-Fi", "1  Wi-Fi 연결"), !proxyStep, () -> proxyStep = false);
        tab(tabs, tr("2  Turn on the web", "2  웹 켜기"), proxyStep, () -> proxyStep = true);
        if (!proxyStep) {
            showQr(WifiJoinQr.guestPayload(r.ssid, r.pass), tr("Wi-Fi QR code for the other phone", "다른 휴대폰용 Wi-Fi QR 코드"), 270);
            text(body, tr("Scan with the other phone’s camera", "다른 휴대폰의 카메라로 스캔하세요"), 20, ink, true, 20);
            text(body, tr("Stay connected even if it says “No internet.” No app is needed.",
                    "‘인터넷 없음’이 떠도 연결을 유지하세요. 앱은 필요 없어요."), 16, ink, false, 8);
            text(body, tr("The code holds the Wi-Fi password. Show it only to a device you trust.",
                    "코드에 Wi-Fi 암호가 들어 있어요. 믿는 기기에만 보여 주세요."), 14, muted, false, 14);
            text(body, tr("Network: ", "네트워크: ") + r.ssid, 14, muted, false, 10);
            button(actions, tr("It joined. Next", "연결했어요. 다음"), ink, surface, v -> {
                proxyStep = true;
                scroll.scrollTo(0, 0);
                render();
            });
            return;
        }
        LinearLayout kinds = row(body, false, 10);
        tab(kinds, "Android", !iphone, () -> iphone = false);
        tab(kinds, "iPhone", iphone, () -> iphone = true);
        step(1, iphone ? tr("On that phone open Settings → Wi-Fi and tap ⓘ next to this network.", "그 휴대폰의 설정 → Wi-Fi에서 이 네트워크 옆 ⓘ를 누르세요.")
                : tr("On that phone open Wi-Fi settings, tap ⚙ next to this network, then edit it.", "그 휴대폰의 Wi-Fi 설정에서 이 네트워크 옆 ⚙를 누르고 수정을 여세요."));
        step(2, iphone ? tr("Choose Configure Proxy → Manual and enter these two values.", "프록시 구성 → 수동을 고르고 두 값을 입력하세요.")
                : tr("Set Proxy to Manual and enter these two values.", "프록시를 ‘수동’으로 바꾸고 두 값을 입력하세요."));
        LinearLayout values = block(body, surface, 14);
        values.setPadding(dp(18), dp(16), dp(8), dp(16));
        copyable(values, iphone ? tr("Server", "서버") : tr("Proxy hostname", "프록시 호스트 이름"), r.address, 25, false, 0);
        copyable(values, iphone ? tr("Port", "포트") : tr("Proxy port", "프록시 포트"), String.valueOf(r.options.port), 25, false, 14);
        step(3, tr("Save, open any website there, then tap Allow web here.", "저장하고 웹사이트를 연 뒤, 여기서 ‘웹 승인’을 누르세요."));
        text(body, tr("Network: ", "네트워크: ") + r.ssid + (iphone ? "" : tr("\nOn a Galaxy, tap View more to find Proxy. Names can differ by maker.",
                "\n갤럭시에서는 ‘더보기’ 안에 프록시가 있어요. 제조사마다 이름이 다를 수 있어요.")), 14, muted, false, 16);

        text(body, tr("Copy the values on that phone", "그 휴대폰에서 값 복사하기"), 18, ink, true, 28);
        text(body, tr("After it joins, scan this to open a page with copy buttons.", "Wi-Fi에 연결한 뒤 스캔하면 복사 버튼이 있는 페이지가 열려요."), 15, muted, false, 8);
        String page = WifiJoinQr.localUrl(r.address, r.options.port, "/guest");
        showQr(page, tr("QR code for the setup page", "안내 페이지 QR 코드"), 210);
        TextView address = text(body, page, 15, ink, true, 14);
        address.setTypeface(android.graphics.Typeface.MONOSPACE, android.graphics.Typeface.BOLD);
        address.setTextDirection(View.TEXT_DIRECTION_LTR);
        text(body, tr("If the page does not open, turn off mobile data on that phone and scan again.",
                "페이지가 안 열리면 그 휴대폰의 모바일 데이터를 끄고 다시 스캔하세요."), 14, muted, false, 14);
        text(body, tr("Only apps that follow the Wi-Fi proxy go online. Set the proxy back to None when you finish.",
                "Wi-Fi 프록시를 따르는 앱에서만 인터넷이 돼요. 다 쓰면 프록시를 ‘없음’으로 되돌리세요."), 14, muted, false, 10);
        LinearLayout more = list(body, 18);
        item(more, 0, tr("Use one address instead (PAC)", "주소 하나로 설정하기(PAC)"), tr("For Wi-Fi settings with automatic proxy", "Wi-Fi 설정에 ‘프록시 자동 구성’이 있을 때"),
                v -> startActivity(new Intent(this, DetailsActivity.class).putExtra(DetailsActivity.SHOW, DetailsActivity.WEB)));
    }

    private void tab(LinearLayout parent, String name, boolean selected, Runnable pick) {
        TextView t = button(parent, name, selected ? ink : soft, selected ? surface : ink, v -> {
            pick.run();
            render();
        });
        t.setTextSize(15);
        t.setSelected(selected);
        LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) t.getLayoutParams();
        p.width = 0;
        p.height = -1;
        p.weight = 1;
        if (parent.getChildCount() > 1) p.leftMargin = dp(8);
        t.setPadding(dp(8), dp(8), dp(8), dp(8));
    }

    private void showCode(RelayService r) {
        ApprovalCode code = r.approvalCode();
        if (code == null || r.checking()) return;
        code.start();
        Sheet s = codeSheet = new Sheet(tr("Six-digit code", "6자리 코드"));
        s.window.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        TextView digits = text(s.body, "", 40, ink, true, 18);
        digits.setTypeface(android.graphics.Typeface.MONOSPACE, android.graphics.Typeface.BOLD);
        digits.setLetterSpacing(.08f);
        digits.setAccessibilityHeading(false);
        TextView left = text(s.body, "", 15, muted, false, 8);
        text(s.body, tr("On the Mac, choose Use six-digit code and enter it. It only confirms this phone. You still approve the Mac here.",
                "Mac에서 ‘6자리 코드로 확인’을 누르고 입력하세요. 이 휴대폰을 확인하는 코드예요. Mac 승인은 여기서 따로 해요."), 15, ink, false, 14);
        s.button(tr("Close", "닫기"), false, null);
        Runnable tick = new Runnable() {
            @Override public void run() {
                String value = code.display();
                if (!resumed || value == null || r != RelayService.running || r.generation() != generation || r.approvalCode() != code
                        || r.checking() || r.remainingBytes() == 0) {
                    s.window.dismiss();
                    return;
                }
                set(digits, value);
                digits.setContentDescription(value.replaceAll("(.)", "$1 ").trim());
                set(left, tr("Changes in " + code.remaining() + " s", code.remaining() + "초 뒤에 바뀌어요"));
                clock.postDelayed(this, 500);
            }
        };
        s.window.setOnDismissListener(d -> {
            clock.removeCallbacks(tick);
            code.stop();
            codeSheet = null;
        });
        s.show();
        tick.run();
    }
}
