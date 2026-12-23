package ai.twolab.relay;

import android.content.res.ColorStateList;
import android.graphics.Rect;
import android.graphics.Typeface;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.View;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.LinearLayout;
import android.widget.TextView;
import java.util.List;

/**
 * The one decision a person makes. It fills the view: the values to compare above, the docked buttons below.
 * Both always refer to the same request, and a stale answer is refused by the policy.
 */
final class RequestPanel {
    private final RelayScreen owner;
    private final LinearLayout page, actions;
    private final HomeState.TapGuard guard = new HomeState.TapGuard();
    private final Runnable answered, addData;
    private Runnable repeat = () -> {};
    private String shown = "";
    // Request numbers start again with every session, so both choices belong to one session.
    private long session, chosen, remembering;

    RequestPanel(RelayScreen owner, Runnable answered, Runnable addData, Bundle saved) {
        this.owner = owner;
        this.answered = answered;
        this.addData = addData;
        long[] kept = saved == null ? null : saved.getLongArray("request");
        if (kept != null) {
            session = kept[0];
            chosen = kept[1];
            remembering = kept[2];
        }
        page = owner.row(owner.content, true, 0);
        actions = owner.row(owner.dock, true, 0);
        page.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_ASSERTIVE);
        page.setVisibility(View.GONE);
        actions.setVisibility(View.GONE);
    }

    /** The buttons can be drawn long before a person sees them. */
    void appeared() { guard.restart(SystemClock.elapsedRealtime()); }

    /** The request on the screen and the choice to remember it survive a rotation. */
    void save(Bundle state) { state.putLongArray("request", new long[]{session, chosen, remembering}); }

    /** Returns true while a request waits for an answer. The owner hides everything else meanwhile. */
    boolean render(RelayService r, List<NetworkPolicy.Client> clients, List<Trouble> troubles) {
        if (r != null && r.session() != session) {
            session = r.session();
            chosen = remembering = 0;
        }
        NetworkPolicy.Client next = r == null ? null : HomeState.request(clients, chosen);
        if (next == null) {
            if (!shown.isEmpty()) {
                shown = "";
                page.removeAllViews();
                actions.removeAllViews();
                page.setVisibility(View.GONE);
                actions.setVisibility(View.GONE);
            }
            return false;
        }
        chosen = next.requestId;
        // A used-up limit refuses every approval. Block still answers.
        boolean mayAllow = HomeState.mayAllow(troubles), full = troubles.contains(Trouble.QUOTA);
        int waiting = HomeState.waiting(clients), generation = r.generation();
        String buttons = HomeState.buttons(generation, next, mayAllow), request = generation + "/" + next.requestId + "/";
        String key = request + next.ip + "/" + next.mac + "/" + next.state + "/" + next.scope + "/" + waiting + "/" + mayAllow + "/" + full;
        guard.show(buttons, SystemClock.elapsedRealtime());
        if (!key.equals(shown)) {
            boolean first = !shown.startsWith(request);
            shown = key;
            draw(r, next, generation, waiting, mayAllow, full, buttons);
            if (first) owner.scroll.scrollTo(0, 0);
        }
        owner.scroll.post(repeat); // After the layout, which also changes without a scroll.
        return true;
    }

    private void draw(RelayService r, NetworkPolicy.Client c, int generation, int waiting, boolean mayAllow, boolean full, String buttons) {
        RelayScreen o = owner;
        RelaySettings options = r.options;
        boolean laptop = c.mac != null;
        page.removeAllViews();
        actions.removeAllViews();
        page.setVisibility(View.VISIBLE);
        actions.setVisibility(View.VISIBLE);

        LinearLayout top = o.row(page, o.stacked(), 8);
        o.text(top, HomeState.asks(c, o.korean), 27, o.ink, true, 0);
        if (waiting > 1) o.button(top, o.tr("+" + (waiting - 1) + " waiting", "+" + (waiting - 1) + " 대기"), v -> {
            if (r != RelayService.running) return;
            NetworkPolicy.Client other = HomeState.after(r.clients(), c.requestId);
            if (other != null) chosen = other.requestId;
            answered.run();
        }).setContentDescription(o.tr("Show the next request, " + (waiting - 1) + " more waiting", "다음 요청 보기, " + (waiting - 1) + "대 더 대기"));
        LinearLayout rule = o.row(page, false, 4);
        o.text(rule, full ? Trouble.QUOTA.title(o.korean) + "." : laptop ? o.tr("Allow only if both match.", "둘 다 같을 때만 승인하세요.")
                : o.tr("Allow only if the IP on that device matches.", "그 기기의 IP와 같을 때만 승인하세요."), 16, o.muted, false, 0);
        if (!full) o.info(rule, o.tr("Allowing this device", "이 기기를 승인하면"), () -> laptop
                ? o.tr("Every app on it uses this phone’s internet: all TCP and UDP ports and ping.", "그 기기의 모든 앱이 휴대폰 인터넷을 써요. 모든 TCP·UDP 포트와 ping을 허용해요.")
                : o.tr("Web only: ", "웹 전용: ") + (!options.https ? "HTTP" : !options.http ? "HTTPS" : o.tr("HTTP and HTTPS", "HTTP와 HTTPS")) + o.tr(". Nothing else.", "만 허용해요."));
        View code = laptop ? compare(o, page, o.tr("Device code", "기기 코드"), MacTrust.code(c.mac)) : null, ip = compare(o, page, "IP", c.ip);

        CheckBox remember = laptop && !c.temporary && mayAllow ? new CheckBox(o) : null;
        if (remember != null) {
            LinearLayout line = o.row(page, false, 20);
            remember.setText(o.tr("Remember this Mac", "이 Mac 기억"));
            remember.setTextSize(16);
            o.flow(remember);
            remember.setTextColor(o.ink);
            remember.setButtonTintList(ColorStateList.valueOf(o.ink));
            remember.setMinHeight(o.dp(48));
            remember.setTranslationX(-o.dp(6)); // The box has a margin of its own.
            line.addView(remember, new LinearLayout.LayoutParams(0, -2, 1));
            o.info(line, o.tr("Remember this Mac", "이 Mac 기억"), () -> o.tr(
                    "Saves its public key fingerprint on this phone. It then connects without asking until you forget or block it.",
                    "이 휴대폰에 공개키 지문을 저장해요. 잊거나 차단할 때까지 묻지 않고 연결돼요."));
        }

        // With large text or a phone on its side a value can be off the screen. All of them then repeat next to the buttons.
        LinearLayout who = o.row(actions, o.stacked(), 0);
        for (String value : laptop ? new String[]{MacTrust.code(c.mac), c.ip} : new String[]{c.ip}) o.text(who, value, 14, o.ink, true, 0);
        who.setPadding(0, 0, 0, o.dp(10));
        who.setVisibility(View.GONE);
        repeat = () -> who.setVisibility(!seen(ip) || code != null && !seen(code) ? View.VISIBLE : View.GONE);
        o.scroll.setOnScrollChangeListener((v, x, y, ox, oy) -> repeat.run());
        LinearLayout pair = o.row(actions, false, 0);
        o.button(pair, o.tr("Block", "차단"), v -> {
            if (guard.ready(buttons, SystemClock.elapsedRealtime())) answer(r, r.authorize(generation, c, false));
        }).setContentDescription(o.tr("Block ", "차단: ") + HomeState.name(c, o.korean) + ", " + c.ip);
        if (!mayAllow && !full) {
            // Block keeps its place and size. Words fill the room of Allow, so Allow never comes up under a tap for Block.
            TextView why = o.text(pair, o.tr("Checking the Wi-Fi…", "Wi-Fi를 확인하고 있어요…"), 15, o.muted, false, 0);
            ((LinearLayout.LayoutParams) why.getLayoutParams()).leftMargin = o.dp(16);
            return;
        }
        String once = full ? Trouble.Fix.ADD_DATA.label(o.korean) : laptop ? o.tr("Allow once", "한 번 승인") : o.tr("Allow web", "웹 승인");
        Button allow = o.primary(pair, once, v -> {
            if (!guard.ready(buttons, SystemClock.elapsedRealtime())) return;
            if (full) addData.run();
            else answer(r, remember != null && remember.isChecked() ? r.remember(generation, c) : r.authorize(generation, c, true));
        });
        RelayScreen.stretch(allow);
        if (!full) allow.setContentDescription(once + ": " + HomeState.name(c, o.korean) + ", " + c.ip);
        if (remember != null) {
            remember.setOnCheckedChangeListener((v, on) -> {
                remembering = on ? c.requestId : 0;
                String text = on ? o.tr("Remember and allow", "기억하고 승인") : once;
                allow.setText(text);
                allow.setContentDescription(text + ": " + HomeState.name(c, o.korean) + ", " + c.ip);
            });
            remember.setChecked(remembering == c.requestId);
        }
        if (mayAllow && !laptop && options.extended && !options.discovery)
            ((LinearLayout.LayoutParams) o.button(page, o.tr("Manual laptop access…", "노트북 수동 승인…"), v -> manual(r, generation, c))
                    .getLayoutParams()).topMargin = o.dp(24);
    }

    /** All of it is on the screen. */
    private static boolean seen(View v) {
        Rect part = new Rect();
        return v.getGlobalVisibleRect(part) && part.height() == v.getHeight();
    }

    /** A value that a person compares with the other screen. */
    static TextView compare(RelayScreen o, LinearLayout box, String label, String value) {
        o.text(box, label, 14, o.muted, false, 24);
        TextView v = o.text(box, value, 30, o.ink, true, 4);
        v.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
        v.setLetterSpacing(0);
        v.setAccessibilityHeading(false);
        v.setTextDirection(View.TEXT_DIRECTION_LTR);
        o.oneLine(v, 30, 34);
        return v;
    }

    private void answer(RelayService r, boolean done) {
        if (!done || r != RelayService.running) owner.show(owner.tr("The request changed. Check it again.",
                "요청이 바뀌었어요. 다시 확인하세요."));
        answered.run();
    }

    private void manual(RelayService r, int generation, NetworkPolicy.Client c) {
        RelayScreen.Sheet sheet = owner.new Sheet(owner.tr("Allow all ports for this laptop?", "이 노트북에 모든 포트를 허용할까요?"));
        compare(owner, sheet.body, "IP", c.ip);
        owner.text(sheet.body, owner.tr(
                "Allow only if the laptop has this IP. The IP then gets all public TCP and UDP ports and ping for this session.",
                "노트북의 IP와 같을 때만 허용하세요. 이번 공유 동안 이 IP에 공인 주소의 모든 TCP·UDP 포트와 ping을 허용해요."),
                16, owner.ink, false, 16);
        sheet.primary(owner.tr("Allow all ports", "모든 포트 허용"),
                () -> answer(r, r == RelayService.running && r.authorizeManual(generation, c)));
        sheet.button(owner.tr("Cancel", "취소"), null);
        sheet.show();
    }
}
