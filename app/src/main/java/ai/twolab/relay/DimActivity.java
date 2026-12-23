package ai.twolab.relay;

import android.app.Activity;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.widget.FrameLayout;
import android.widget.TextView;
import java.util.List;
import java.util.Random;

/** An almost black screen that keeps the phone awake while it shares. No system setting changes. */
public final class DimActivity extends Activity {
    private static final long MOVE = 30_000;
    private final Handler clock = new Handler(Looper.getMainLooper());
    private final Random random = new Random();
    private final HomeState.Speed speed = new HomeState.Speed();
    private FrameLayout frame;
    private TextView words;
    private boolean korean;
    private long moved;
    private final Runnable refresh = new Runnable() {
        @Override public void run() {
            if (render()) clock.postDelayed(this, 1000);
            else finish();
        }
    };

    private String tr(String en, String ko) { return korean ? ko : en; }

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        korean = RelaySettings.isKorean(this);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        WindowManager.LayoutParams look = getWindow().getAttributes();
        look.screenBrightness = WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_OFF; // The lowest level, not off.
        getWindow().setAttributes(look);
        getWindow().setDecorFitsSystemWindows(false);
        words = new TextView(this);
        words.setTextColor(0xff7a7a7a);
        words.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        words.setGravity(Gravity.CENTER);
        words.setLineSpacing(0, 1.3f);
        int side = Math.round(16 * getResources().getDisplayMetrics().density);
        words.setPadding(side, 0, side, 0);
        frame = new FrameLayout(this);
        frame.setBackgroundColor(0xff000000);
        frame.addView(words, new FrameLayout.LayoutParams(-2, -2));
        frame.setOnClickListener(v -> finish());
        frame.setContentDescription(tr("Dimmed screen. Tap to return.", "어두운 화면. 누르면 돌아가요."));
        // Until the text has a size it stays invisible, so it never starts in a corner.
        words.setAlpha(0);
        frame.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, or, ob) -> { if (r - l != or - ol || b - t != ob - ot) v.post(this::move); });
        setContentView(frame);
        WindowInsetsController bars = frame.getWindowInsetsController();
        // Hiding the navigation bar too makes Android cover the screen with a full-screen hint.
        if (bars != null) bars.hide(WindowInsets.Type.statusBars());
    }

    /** Another place every half minute, so no pixel shows the same text for long. */
    private void move() {
        int wide = frame.getWidth() - words.getWidth(), high = frame.getHeight() - words.getHeight();
        if (wide <= 0 || high <= 0) return;
        moved = SystemClock.elapsedRealtime();
        words.setX(random.nextInt(wide));
        words.setY(high * .1f + random.nextInt(Math.max(1, (int) (high * .8f))));
        words.setAlpha(1);
    }

    /** False when sharing ended, the choice is off or something new needs a person. */
    private boolean render() {
        RelayService r = RelayService.running;
        if (r == null || r.address.isEmpty() || !r.dims()) return false;
        List<NetworkPolicy.Client> clients = r.clients();
        List<Trouble> troubles = HomeState.troubles(r.remainingBytes() == 0, r.checking(), r.offline(), r.discoveryFailed);
        long rx = 0, tx = 0, now = SystemClock.elapsedRealtime();
        if (RelayScreen.dimmer.news(r.session(), clients, troubles, now)) return false;
        for (NetworkPolicy.Client c : clients) { rx += c.rx; tx += c.tx; }
        speed.sample(rx, tx, now);
        int connected = HomeState.connected(clients);
        String state = HomeState.request(clients) != null ? tr("Approval needed", "승인이 필요해요")
                : troubles.isEmpty() ? tr("Sharing", "공유 중") : troubles.get(0).title(korean);
        RelayScreen.set(words, state + "  ·  " + (connected == 1 ? tr("1 device", "기기 1대")
                : tr(connected + " devices", "기기 " + connected + "대"))
                + "\n↓ " + RelayScreen.size(speed.down()) + "/s   ↑ " + RelayScreen.size(speed.up()) + "/s"
                + "\n" + tr("Tap to return", "누르면 돌아가요"));
        if (moved > 0 && now - moved >= MOVE) move();
        return true;
    }

    @Override protected void onResume() {
        super.onResume();
        RelayScreen.dimmer.darken();
        clock.removeCallbacks(refresh);
        refresh.run();
    }

    @Override protected void onPause() {
        clock.removeCallbacks(refresh);
        super.onPause();
        // Leaving in any way ends the dimmed screen. The home screen starts it again when it applies.
        finish();
    }
}
