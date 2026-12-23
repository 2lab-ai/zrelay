package ai.twolab.relay;

import android.content.res.ColorStateList;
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
 * The one decision a person makes. The card compares the device, the docked buttons answer.
 * Both always refer to the same request, and a stale answer is refused by the policy.
 */
final class RequestPanel {
    private final RelayScreen owner;
    private final LinearLayout card, actions;
    private final HomeState.TapGuard guard = new HomeState.TapGuard();
    private final Runnable answered;
    private String shown = "";
    // Request numbers start again with every session, so both choices belong to one session.
    private long session, chosen, remembering;

    RequestPanel(RelayScreen owner, Runnable answered, Bundle saved) {
        this.owner = owner;
        this.answered = answered;
        long[] kept = saved == null ? null : saved.getLongArray("request");
        if (kept != null) {
            session = kept[0];
            chosen = kept[1];
            remembering = kept[2];
        }
        card = owner.row(owner.content, true, 0);
        actions = owner.row(owner.dock, true, 0);
        card.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_ASSERTIVE);
        card.setVisibility(View.GONE);
        actions.setVisibility(View.GONE);
    }

    /** The buttons can be drawn long before a person sees them. */
    void appeared() { guard.restart(SystemClock.elapsedRealtime()); }

    /** The request on the card and the choice to remember it survive a rotation. */
    void save(Bundle state) { state.putLongArray("request", new long[]{session, chosen, remembering}); }

    static String title(NetworkPolicy.Client client, boolean korean) {
        if (client.mac == null) return korean ? "다른 기기가 웹 사용을 요청해요" : "A device asks to use the web";
        if (client.temporary) return korean ? "노트북이 연결을 요청해요" : "A laptop asks to connect";
        return korean ? "Mac이 연결을 요청해요" : "A Mac asks to connect";
    }

    static String name(NetworkPolicy.Client client, boolean korean) {
        if (client.mac != null) return (client.temporary ? korean ? "노트북 " : "Laptop " : "Mac ")
                + MacTrust.code(client.mac).substring(0, 4);
        if (client.scope == NetworkPolicy.Scope.FULL) return korean ? "노트북" : "Laptop";
        return korean ? "다른 휴대폰 · 브라우저" : "Other phone or browser";
    }

    static String protocols(RelaySettings o, boolean korean) {
        return o.http && o.https ? korean ? "HTTP와 HTTPS" : "HTTP and HTTPS" : o.http ? "HTTP" : "HTTPS";
    }

    boolean showing() { return !shown.isEmpty(); }

    /** Returns true while a request waits for an answer. */
    boolean render(RelayService r, List<NetworkPolicy.Client> clients, List<Trouble> troubles) {
        if (r != null && r.session() != session) {
            session = r.session();
            chosen = remembering = 0;
        }
        NetworkPolicy.Client next = r == null ? null : HomeState.request(clients, chosen);
        if (next == null) {
            if (!shown.isEmpty()) {
                shown = "";
                card.removeAllViews();
                actions.removeAllViews();
                card.setVisibility(View.GONE);
                actions.setVisibility(View.GONE);
            }
            return false;
        }
        chosen = next.requestId;
        // A used-up limit refuses every approval. Its card leads, and Block still answers below it.
        boolean mayAllow = HomeState.mayAllow(troubles), behind = HomeState.top(true, troubles) == HomeState.Top.TROUBLE;
        int waiting = HomeState.waiting(clients), generation = r.generation(), place = behind ? 1 : 0;
        String buttons = HomeState.buttons(generation, next, mayAllow), request = generation + "/" + next.requestId + "/";
        String key = request + next.ip + "/" + next.mac + "/" + next.state + "/" + next.scope + "/" + waiting + "/" + mayAllow + "/" + behind;
        guard.show(buttons, SystemClock.elapsedRealtime());
        if (!key.equals(shown)) {
            boolean first = !shown.startsWith(request);
            shown = key;
            if (owner.content.indexOfChild(card) != place) {
                owner.content.removeView(card);
                owner.content.addView(card, place);
            }
            draw(r, next, generation, waiting, mayAllow, behind, buttons);
            if (first) owner.scroll.scrollTo(0, 0);
        }
        return true;
    }

    private void draw(RelayService r, NetworkPolicy.Client c, int generation, int waiting, boolean mayAllow, boolean behind, String buttons) {
        RelayScreen o = owner;
        int back = o.ink, front = o.paper, quiet = o.getColor(R.color.faint);
        RelaySettings options = r.options;
        card.removeAllViews();
        actions.removeAllViews();
        card.setVisibility(View.VISIBLE);
        actions.setVisibility(View.VISIBLE);

        LinearLayout box = o.block(card, back, behind ? 12 : 2);
        LinearLayout top = o.row(box, false, 0);
        o.icon(top, R.drawable.ic_ask, null, null).setImageTintList(ColorStateList.valueOf(front));
        TextView label = o.text(top, o.tr("Approval needed", "승인이 필요해요"), 15, front, true, 0);
        ((LinearLayout.LayoutParams) label.getLayoutParams()).leftMargin = o.dp(10);
        if (waiting > 1) o.button(o.stacked() ? box : top, o.tr("+" + (waiting - 1) + " waiting", "+" + (waiting - 1) + " 대기"), quiet, front, v -> {
            if (r != RelayService.running) return;
            NetworkPolicy.Client other = HomeState.after(r.clients(), c.requestId);
            if (other != null) chosen = other.requestId;
            answered.run();
        }).setContentDescription(o.tr("Show the next request, " + (waiting - 1) + " more waiting", "다음 요청 보기, " + (waiting - 1) + "대 더 대기"));
        o.text(box, title(c, o.korean), 24, front, true, 14);
        boolean laptop = c.mac != null;
        o.text(box, !laptop ? o.tr("Allow only if that device shows this Wi-Fi IP.", "그 기기의 Wi-Fi IP가 아래와 같을 때만 승인하세요.")
                : c.temporary ? o.tr("Allow only if Connect on the laptop shows the same code and IP.",
                        "노트북의 Connect에 나온 코드와 IP가 아래와 같을 때만 승인하세요.")
                : o.tr("Allow only if the Mac shows the same code and IP.", "Mac에 나온 코드와 IP가 아래와 같을 때만 승인하세요."),
                15, front, false, 8);
        if (laptop) compare(box, c.temporary ? o.tr("Connect code", "Connect 기기 코드") : o.tr("Mac device code", "Mac 기기 코드"),
                MacTrust.code(c.mac), 28, 33);
        compare(box, "IP", c.ip, laptop ? 20 : 28, 31);
        o.text(box, laptop ? o.tr("Every app on it will use this phone’s internet: all TCP and UDP ports and ping.",
                        "승인하면 그 기기의 모든 앱이 휴대폰 인터넷을 써요. 모든 TCP·UDP 포트와 ping을 허용해요.")
                : o.tr("Web only: ", "웹 전용: ") + protocols(options, o.korean) + o.tr(". Nothing else.", "만 허용해요."), 14, front, false, 16);

        CheckBox remember = null;
        if (laptop && !c.temporary && mayAllow) {
            remember = new CheckBox(o);
            remember.setText(o.tr("Remember this Mac", "이 Mac 기억"));
            remember.setTextSize(16);
            o.flow(remember);
            remember.setTextColor(front);
            remember.setButtonTintList(ColorStateList.valueOf(front));
            remember.setMinHeight(o.dp(48));
            LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, -2);
            p.topMargin = o.dp(6);
            p.leftMargin = -o.dp(6);
            box.addView(remember, p);
            o.text(box, o.tr("Saves its public key fingerprint on this phone. It then connects without asking until you forget or block it.",
                    "이 휴대폰에 공개키 지문을 저장해요. 잊거나 차단할 때까지 묻지 않고 연결돼요."), 14, front, false, 0);
        }

        LinearLayout who = o.row(actions, true, 0);
        TextView id = o.text(who, (laptop ? MacTrust.code(c.mac) + "  ·  " : "") + c.ip, 14, o.ink, true, 0);
        id.setPadding(0, 0, 0, o.dp(10));
        who.setVisibility(behind ? View.VISIBLE : View.GONE);
        // Repeat the values next to the buttons when the card is out of sight.
        o.scroll.setOnScrollChangeListener((v, x, y, ox, oy) ->
                who.setVisibility(showing() && (behind || y > box.getBottom() / 2) ? View.VISIBLE : View.GONE));
        LinearLayout pair = o.row(actions, false, 0);
        Button block = o.button(pair, o.tr("Block", "차단"), o.soft, o.ink, v -> {
            if (guard.ready(buttons, SystemClock.elapsedRealtime())) answer(r, r.authorize(generation, c, false));
        });
        block.setMinimumHeight(o.dp(56));
        block.setContentDescription(o.tr("Block ", "차단: ") + name(c, o.korean) + ", " + c.ip);
        if (!mayAllow) {
            // Block keeps its place and size. Words fill the room of Allow, so Allow never comes up under a tap for Block.
            TextView why = o.text(pair, behind ? o.tr("Add data before you allow it.", "승인하려면 데이터를 추가하세요.")
                    : o.tr("Checking the Wi-Fi…", "Wi-Fi를 확인하고 있어요…"), 15, o.muted, false, 0);
            ((LinearLayout.LayoutParams) why.getLayoutParams()).leftMargin = o.dp(16);
            return;
        }
        String once = laptop ? o.tr("Allow once", "한 번 승인") : o.tr("Allow web", "웹 승인");
        CheckBox choice = remember;
        Button allow = o.button(pair, once, o.ink, o.surface, v -> {
            if (!guard.ready(buttons, SystemClock.elapsedRealtime())) return;
            answer(r, choice != null && choice.isChecked() ? r.remember(generation, c) : r.authorize(generation, c, true));
        });
        allow.setMinimumHeight(o.dp(56));
        allow.setTextSize(18);
        LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) allow.getLayoutParams();
        p.width = 0;
        p.weight = 1;
        allow.setContentDescription(once + ": " + name(c, o.korean) + ", " + c.ip);
        if (remember != null) {
            remember.setOnCheckedChangeListener((v, on) -> {
                remembering = on ? c.requestId : 0;
                String text = on ? o.tr("Remember and allow", "기억하고 승인") : once;
                allow.setText(text);
                allow.setContentDescription(text + ": " + name(c, o.korean) + ", " + c.ip);
            });
            remember.setChecked(remembering == c.requestId);
        }
        if (!laptop && options.extended && !options.discovery)
            o.button(box, o.tr("Manual laptop access…", "노트북 수동 승인…"), quiet, front, v -> manual(r, generation, c));
    }

    private void compare(LinearLayout box, String label, String value, int size, int widest) {
        owner.text(box, label, 14, owner.paper, false, 16);
        TextView v = owner.text(box, value, size, owner.paper, true, 4);
        v.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
        v.setLetterSpacing(0);
        v.setAccessibilityHeading(false);
        v.setTextDirection(View.TEXT_DIRECTION_LTR);
        owner.oneLine(v, size, widest);
    }

    private void answer(RelayService r, boolean done) {
        if (!done || r != RelayService.running) owner.show(owner.tr("The request changed. Check it again.",
                "요청이 바뀌었어요. 다시 확인하세요."));
        answered.run();
    }

    private void manual(RelayService r, int generation, NetworkPolicy.Client c) {
        RelayScreen.Sheet sheet = owner.new Sheet(owner.tr("Allow all ports for this laptop?", "이 노트북에 모든 포트를 허용할까요?"));
        owner.text(sheet.body, c.ip, 22, owner.ink, true, 12);
        owner.text(sheet.body, owner.tr(
                "Check the IP on your laptop. Without discovery, this grants that IP access to all public TCP and UDP ports and ping for this session. For another phone, choose Allow web instead.",
                "노트북의 IP와 같은지 확인하세요. 자동 검색이 꺼져 있어 이번 공유 동안 이 IP에 공인 주소의 모든 TCP·UDP 포트와 ping을 허용해요. 다른 휴대폰이면 ‘웹 승인’을 누르세요."),
                15, owner.ink, false, 10);
        sheet.button(owner.tr("Allow all ports", "모든 포트 허용"), true,
                () -> answer(r, r == RelayService.running && r.authorizeManual(generation, c)));
        sheet.button(owner.tr("Cancel", "취소"), false, null);
        sheet.show();
    }
}
