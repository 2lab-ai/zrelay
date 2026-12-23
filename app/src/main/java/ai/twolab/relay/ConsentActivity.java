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
        for (String[] part : new SharingNotice(korean).parts(Build.VERSION.SDK_INT >= 33, options.discovery, options.http, options.extended)) {
            text(content, part[0], 17, ink, true, content.getChildCount() == 0 ? 8 : 24);
            text(content, part[1], 16, ink, false, 8);
        }
        ((LinearLayout.LayoutParams) item(content, tr("Privacy policy", "개인정보 처리방침"), "", v -> openPrivacy()).getLayoutParams()).topMargin = dp(16);
        LinearLayout answers = row(dock, stacked(), 0);
        dock.setVisibility(View.VISIBLE);
        button(answers, tr("Cancel", "취소"), v -> finish());
        Button agree = primary(answers, tr("Agree and start", "동의하고 시작"), v -> {
            options.acceptNotice(this);
            setResult(RESULT_OK);
            finish();
        });
        if (!stacked()) stretch(agree);
    }
}
