package ai.twolab.relay;

import android.os.Bundle;
import android.view.View;
import android.widget.LinearLayout;
import android.widget.TextView;

/** The last service events. Android writes them without destinations, names or client addresses. */
public final class HistoryActivity extends RelayScreen {
    private LinearLayout rows, answers;
    private TextView now;

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        heading(tr("Connection history", "연결 기록"));
        LinearLayout power = block(content, surface, 2);
        text(power, tr("Right now", "지금 전원 상태"), 17, ink, true, 0);
        now = text(power, "", 15, ink, false, 10);
        text(power, tr("If sharing stops after lock, compare the times below. Low Power Standby can pause the network while the screen is off. In Android’s battery settings, choose Unrestricted for zRelay if you can.",
                "잠근 뒤 공유가 끊기면 아래 시각과 비교하세요. 저전력 대기는 화면이 꺼진 동안 네트워크를 멈출 수 있어요. Android 배터리 설정에서 zRelay를 ‘제한 없음’으로 바꿀 수 있어요."), 14, muted, false, 8);
        rows = row(content, true, 18);
        answers = row(dock, false, 0);
        load();
    }

    @Override protected void onResume() {
        super.onResume();
        SharingHistory.current(this, korean, status -> { if (!isFinishing() && !isDestroyed()) set(now, status); });
    }

    private void load() {
        SharingHistory.recent(this, korean, all -> {
            if (isFinishing() || isDestroyed()) return;
            rows.removeAllViews();
            answers.removeAllViews();
            if (all == null || all.isEmpty()) {
                text(rows, all == null ? tr("Could not read the history", "기록을 읽지 못했어요") : tr("Nothing here yet", "아직 기록이 없어요"),
                        21, ink, true, 24);
                text(rows, all == null ? tr("Close this screen and open it again.", "화면을 닫고 다시 열어 보세요.")
                        : tr("Starts, stops and drops appear here. zRelay never lists the sites you open.",
                                "시작, 종료, 끊김이 여기에 남아요. 방문한 사이트는 기록하지 않아요."), 15, muted, false, 10);
                dock.setVisibility(View.GONE);
                return;
            }
            text(rows, tr("Last 10 events, newest first. The small line shows the power state at that time. It alone does not prove the cause. ? means unknown.",
                    "최근 10건을 새 기록부터 보여요. 작은 글씨는 그때의 전원 상태예요. 그것만으로 원인이 정해지지는 않아요. ?는 확인할 수 없는 값이에요."), 15, muted, false, 4);
            LinearLayout card = list(rows, 16);
            for (String event : all.split("\n\n")) {
                // Date, event, then one or two lines about the power state.
                String[] lines = event.split("\n", 3);
                if (card.getChildCount() > 0) divider(card);
                LinearLayout box = row(card, true, 0);
                box.setPadding(dp(16), dp(14), dp(16), dp(14));
                text(box, lines.length > 1 ? lines[1] : event, 16, ink, true, 0);
                text(box, lines[0], 14, ink, false, 6);
                if (lines.length > 2) text(box, lines[2], 14, muted, false, 4);
                box.setFocusable(true);
            }
            dock.setVisibility(View.VISIBLE);
            for (boolean copy : new boolean[]{true, false}) {
                android.widget.Button b = button(answers, copy ? tr("Copy", "복사") : tr("Clear", "삭제"), soft, ink, v -> {
                    if (copy) copy(tr("zRelay connection history", "zRelay 연결 기록"), all, true);
                    else clear();
                });
                LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) b.getLayoutParams();
                p.width = 0;
                p.weight = 1;
            }
        });
    }

    private void clear() {
        Sheet s = new Sheet(tr("Clear all connection history?", "연결 기록을 모두 삭제할까요?"));
        text(s.body, tr("Sharing and saved Wi-Fi settings stay as they are.", "공유 상태와 저장된 Wi-Fi 설정은 그대로예요."), 15, ink, false, 12);
        s.button(tr("Clear", "삭제"), true, () -> SharingHistory.clear(this, ok -> {
            if (isFinishing() || isDestroyed()) return;
            if (!ok) show(tr("Could not clear the history.", "기록을 삭제하지 못했어요."));
            load();
        }));
        s.button(tr("Cancel", "취소"), false, null);
        s.show();
    }
}
