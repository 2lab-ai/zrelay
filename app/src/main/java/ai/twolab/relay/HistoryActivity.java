package ai.twolab.relay;

import android.os.Bundle;
import android.widget.LinearLayout;

/** The last service events: what happened and when. The copied text also has the power state of each one. */
public final class HistoryActivity extends RelayScreen {
    private LinearLayout rows, answers;

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        heading(tr("Connection history", "연결 기록"));
        rows = row(content, true, 0);
        answers = row(dock, false, 0);
        load();
    }

    private void load() {
        SharingHistory.recent(this, korean, all -> {
            if (isFinishing() || isDestroyed()) return;
            rows.removeAllViews();
            answers.removeAllViews();
            boolean any = all != null && !all.isEmpty();
            dock.setVisibility(any ? android.view.View.VISIBLE : android.view.View.GONE);
            if (!any) {
                text(rows, all == null ? tr("Could not read the history", "기록을 읽지 못했어요") : tr("Nothing here yet", "아직 기록이 없어요"),
                        21, ink, true, 12);
                if (all == null) text(rows, tr("Close this screen and open it again.", "화면을 닫고 다시 열어 보세요."), 16, muted, false, 8);
                return;
            }
            for (String event : all.split("\n\n")) {
                // Date, event, then the power state.
                String[] lines = event.split("\n", 3);
                LinearLayout box = row(rows, true, 0);
                box.setPadding(0, dp(12), 0, dp(12));
                text(box, lines.length > 1 ? lines[1] : event, 16, ink, false, 0);
                if (lines.length > 1) text(box, lines[0], 14, muted, false, 4);
                box.setFocusable(true);
            }
            stretch(button(answers, tr("Copy", "복사"), v -> copy(tr("zRelay connection history", "zRelay 연결 기록"), all, true)));
            stretch(button(answers, tr("Clear", "삭제"), v -> clear()));
        });
    }

    private void clear() {
        Sheet s = new Sheet(tr("Clear all connection history?", "연결 기록을 모두 삭제할까요?"));
        s.primary(tr("Clear", "삭제"), () -> SharingHistory.clear(this, ok -> {
            if (isFinishing() || isDestroyed()) return;
            if (!ok) show(tr("Could not clear the history.", "기록을 삭제하지 못했어요."));
            load();
        }));
        s.button(tr("Cancel", "취소"), null);
        s.show();
    }
}
