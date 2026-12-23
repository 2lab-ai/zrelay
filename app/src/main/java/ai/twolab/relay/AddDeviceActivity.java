package ai.twolab.relay;

import android.content.Intent;
import android.graphics.Typeface;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.widget.LinearLayout;
import android.widget.TextView;
import java.util.Arrays;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/** The code for one more device. It never grants access by itself and closes once the device is connected. */
public final class AddDeviceActivity extends RelayScreen {
    static final String PHONE = "ai.twolab.relay.PHONE";
    static final int RESTART = RESULT_FIRST_USER;
    // The other device needs both hands. The code stays on the screen for a few minutes.
    private static final long STAY_ON = 5 * 60_000L;
    private static final int CODE = 270;
    private final Handler clock = new Handler(Looper.getMainLooper());
    // The devices that were connected when this screen opened. Any other one can be the device being added.
    private final Set<String> before = new HashSet<>();
    private boolean phone, resumed, asking;
    private int generation;
    private long session;
    private String drawn;
    private RequestPanel requests;
    private LinearLayout body, actions;
    private QrView qr;
    private final Runnable refresh = new Runnable() {
        @Override public void run() {
            render();
            clock.postDelayed(this, 500);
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
        // A rotation goes on with the same device. Another session begins again.
        if (kept != null && saved.getLong("session") == session) before.addAll(Arrays.asList(kept));
        else before.addAll(HomeState.connectedDevices(r.clients()));
        heading(phone ? tr("Add another phone", "다른 휴대폰 추가") : tr("Add a laptop", "노트북 추가"));
        // A used-up limit closes this screen, so there is no data to add here.
        requests = new RequestPanel(this, this::render, this::finish, saved);
        body = row(content, true, 0);
        actions = row(dock, true, 0);
    }

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        if (requests == null) return;
        requests.save(state);
        state.putLong("session", session);
        state.putStringArray("before", before.toArray(new String[0]));
    }

    @Override protected void onResume() {
        super.onResume();
        resumed = true;
        RelayService.decide(true);
        clock.removeCallbacks(refresh);
        refresh.run();
    }

    @Override public void onWindowFocusChanged(boolean on) {
        super.onWindowFocusChanged(on);
        if (on && requests != null) requests.appeared();
    }

    @Override protected void onPause() {
        resumed = false;
        RelayService.decide(false);
        clock.removeCallbacks(refresh);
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
        boolean asked = requests.render(r, clients, HomeState.troubles(false, r.checking(), r.offline(), r.discoveryFailed));
        dimmer.asked(asked, SystemClock.elapsedRealtime());
        if (!asked && HomeState.added(clients, before, phone, r.options.allApps()) != null) {
            // The home screen lists the device. Until it is there, a second tap on Allow goes nowhere.
            dimmer.darken();
            finish();
            return;
        }
        if (asked && !asking) closeSheet();
        asking = asked;
        String identity = WifiJoinQr.identity(r.options.discovery, r.discoveryReady, r.fullFingerprint);
        String key = identity + "/" + r.discoveryFailed + "/" + (r.approvalCode() != null);
        if (!key.equals(drawn)) {
            drawn = key;
            draw(r, identity);
        }
        for (View v : new View[]{head, body, actions}) v.setVisibility(asked ? View.GONE : View.VISIBLE);
        dock.setVisibility(asked || actions.getChildCount() > 0 ? View.VISIBLE : View.GONE);
    }

    private void draw(RelayService r, String identity) {
        if (qr != null) qr.clear();
        body.removeAllViews();
        actions.removeAllViews();
        if (phone) drawPhone(r);
        else drawLaptop(r, identity);
    }

    private QrView showQr(LinearLayout parent, String payload, String label, int side) {
        QrView view = new QrView(this, side, label);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-2, -2);
        p.gravity = Gravity.CENTER_HORIZONTAL;
        p.topMargin = dp(8);
        if (view.encode(payload)) parent.addView(view, p);
        else text(parent, tr("This name or password does not fit a QR code.", "이름이나 암호를 QR에 담을 수 없어요."), 16, ink, false, 16);
        return view;
    }

    private void details(String name, boolean download) {
        item(body, name, "", v -> startActivity(new Intent(this, DetailsActivity.class).putExtra(DetailsActivity.DOWNLOAD, download)));
    }

    private void drawLaptop(RelayService r, String identity) {
        if (identity != null) {
            qr = showQr(body, WifiJoinQr.payload(r.ssid, r.pass, identity), tr("Wi-Fi QR code for the laptop", "노트북용 Wi-Fi QR 코드"), CODE);
            text(body, tr("On the Mac, open zRelay and choose Scan Wi-Fi QR code.", "Mac에서 zRelay를 열고 ‘Wi-Fi QR 코드 스캔’을 누르세요."), 16, ink, false, 20);
        } else if (r.discoveryFailed) {
            text(body, Trouble.DISCOVERY.title(korean), 21, ink, true, 12);
            primary(actions, Trouble.DISCOVERY.fix.label(korean), v -> {
                setResult(RESTART);
                finish();
            });
            return;
        } else {
            // As high as the code that follows.
            TextView wait = text(body, tr("Preparing the code…", "코드를 준비하고 있어요…"), 16, muted, false, 8);
            wait.setGravity(Gravity.CENTER);
            wait.setMinHeight(dp(CODE));
        }
        ((LinearLayout.LayoutParams) body.getChildAt(body.getChildCount() - 1).getLayoutParams()).bottomMargin = dp(20);
        details(tr("Windows, Linux or no camera", "Windows, Linux 또는 카메라 없음"), false);
        details(tr("Get zRelay for the laptop", "노트북에 zRelay 설치"), true);
        if (r.approvalCode() != null) item(body, tr("Show six-digit code", "6자리 코드 보기"), "", v -> showCode(r));
    }

    /** One numbered step. Its values and its explanation belong on the same line or right below it. */
    private LinearLayout step(int number, String words) {
        LinearLayout line = row(body, false, 16);
        line.setGravity(Gravity.TOP);
        text(line, String.valueOf(number), 16, ink, true, 0);
        LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) line.getChildAt(0).getLayoutParams();
        p.weight = 0;
        p.width = dp(largeText() ? 36 : 24);
        text(line, words, 16, ink, false, 0);
        return line;
    }

    private void drawPhone(RelayService r) {
        qr = showQr(body, WifiJoinQr.guestPayload(r.ssid, r.pass), tr("Wi-Fi QR code for the other phone", "다른 휴대폰용 Wi-Fi QR 코드"), CODE);
        step(1, tr("Scan with the other phone’s camera. Stay connected if it says “No internet.”", "다른 휴대폰의 카메라로 스캔하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요."));
        String proxy = tr("Set that network’s proxy to Manual with these values.", "그 네트워크의 프록시를 수동으로 바꾸고 이 값을 넣으세요.");
        info(step(2, proxy), tr("Proxy on the other phone", "다른 휴대폰의 프록시"), () -> tr(
                "Android: Wi-Fi settings, tap ⚙ next to the network, edit it and open Proxy. On a Galaxy, tap View more first.\n\niPhone: Settings, Wi-Fi, tap ⓘ next to the network, then Configure Proxy.\n\nOnly apps that follow the Wi-Fi proxy go online. Set the proxy back to None when you finish.",
                "Android: Wi-Fi 설정에서 네트워크 옆 ⚙를 누르고 수정에서 프록시를 여세요. 갤럭시는 더보기를 먼저 누르세요.\n\niPhone: 설정의 Wi-Fi에서 네트워크 옆 ⓘ를 누르고 프록시 구성을 여세요.\n\nWi-Fi 프록시를 따르는 앱에서만 인터넷이 돼요. 다 쓰면 프록시를 없음으로 되돌리세요."));
        for (String[] value : new String[][]{{tr("Proxy server", "프록시 서버"), r.address}, {tr("Proxy port", "프록시 포트"), String.valueOf(r.options.port)}}) {
            LinearLayout line = row(body, stacked(), 8);
            line.setPadding(dp(largeText() ? 36 : 24), 0, 0, 0);
            TextView label = text(line, value[0], 16, muted, false, 0), v = text(line, value[1], 20, ink, true, 0);
            if (!stacked()) { // Room for the longest address on one line.
                ((LinearLayout.LayoutParams) label.getLayoutParams()).weight = 5;
                ((LinearLayout.LayoutParams) v.getLayoutParams()).weight = 8;
            }
            oneLine(v, 20, largeText() ? 24 : 20);
            v.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
            v.setTextDirection(View.TEXT_DIRECTION_LTR);
            v.setAccessibilityHeading(false);
        }
        ((LinearLayout.LayoutParams) step(3, tr("Open any website there.", "그 휴대폰에서 웹사이트를 여세요.")).getLayoutParams()).bottomMargin = dp(20);
        item(body, tr("Copy the values on that phone", "그 휴대폰에서 값 복사하기"), "", v -> {
            String page = WifiJoinQr.localUrl(r.address, r.options.port, "/guest");
            Sheet s = new Sheet(tr("Scan after it joins the Wi-Fi", "Wi-Fi에 연결한 뒤 스캔하세요"));
            showQr(s.body, page, tr("QR code for the setup page", "안내 페이지 QR 코드"), 210);
            TextView address = text(s.body, page, 16, ink, true, 14);
            address.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
            address.setTextDirection(View.TEXT_DIRECTION_LTR);
            text(s.body, tr("If the page does not open, turn off mobile data on that phone.", "페이지가 안 열리면 그 휴대폰의 모바일 데이터를 끄세요."), 16, ink, false, 14);
            s.close();
            s.show();
        });
        details(tr("Wi-Fi password and addresses", "Wi-Fi 암호와 주소"), false);
    }

    private void showCode(RelayService r) {
        ApprovalCode code = r.approvalCode();
        if (code == null || r.checking()) return;
        code.start();
        Sheet s = new Sheet(tr("Six-digit code", "6자리 코드"));
        s.window.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        TextView digits = text(s.body, "", 40, ink, true, 18);
        digits.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
        digits.setLetterSpacing(.08f);
        digits.setAccessibilityHeading(false);
        text(s.body, tr("On the Mac, choose Use six-digit code and enter it.", "Mac에서 ‘6자리 코드로 확인’을 누르고 입력하세요."), 16, ink, false, 14);
        s.close();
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
                clock.postDelayed(this, 500);
            }
        };
        s.window.setOnDismissListener(d -> {
            clock.removeCallbacks(tick);
            code.stop();
        });
        s.show();
        tick.run();
    }
}
