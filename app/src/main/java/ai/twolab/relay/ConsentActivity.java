package ai.twolab.relay;

import android.os.Build;
import android.os.Bundle;
import android.view.View;
import android.widget.Button;
import android.widget.LinearLayout;

/** The whole notice stays on this screen, in short parts, with both answers always in view. */
public final class ConsentActivity extends RelayScreen {
    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        // Accept exactly the choices that the text below describes.
        RelaySettings options = RelaySettings.load(this);
        heading(tr("Before you share", "공유하기 전에"));
        text(content, options.allApps() ? tr("Share this phone’s internet?", "휴대폰 인터넷을 공유할까요?")
                : options.extended ? tr("Allow TCP, UDP and ping?", "TCP·UDP와 ping을 허용할까요?")
                : tr("Use this phone as a web proxy?", "휴대폰을 웹 프록시로 쓸까요?"), 25, ink, true, 6);
        for (String[] part : new SharingNotice(korean).parts(Build.VERSION.SDK_INT >= 33, options.discovery, options.http, options.extended)) {
            text(content, part[0], 17, ink, true, 24);
            text(content, part[1], 15, ink, false, 8);
        }
        LinearLayout more = list(content, 26);
        item(more, 0, tr("Privacy policy", "개인정보 처리방침"), "", v -> openPrivacy());
        LinearLayout answers = row(dock, largeText(), 0);
        dock.setVisibility(View.VISIBLE);
        Button cancel = button(answers, tr("Cancel", "취소"), soft, ink, v -> finish());
        Button agree = button(answers, tr("Agree and start", "동의하고 시작"), ink, surface, v -> {
            options.acceptNotice(this);
            setResult(RESULT_OK);
            finish();
        });
        for (Button b : new Button[]{cancel, agree}) b.setMinimumHeight(dp(56));
        if (!largeText()) {
            LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) agree.getLayoutParams();
            p.width = 0;
            p.weight = 1;
        }
    }
}
