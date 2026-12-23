package ai.twolab.relay;

import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.WindowManager;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;

/** Names, addresses and codes for setups that a QR code cannot do. Reached only by a tap. */
public final class DetailsActivity extends RelayScreen {
    static final String DOWNLOAD = "ai.twolab.relay.DOWNLOAD";
    private static final String HIDDEN = "••••••••";
    private final Handler clock = new Handler(Looper.getMainLooper());
    private final Runnable hide = () -> reveal(false);
    private final Runnable watch = new Runnable() {
        @Override public void run() {
            RelayService r = RelayService.running;
            if (!AddDeviceActivity.ready(r) || r.generation() != generation) finish();
            else clock.postDelayed(this, 1000);
        }
    };
    private int generation;
    private TextView password;
    private ImageView show;
    private String secret = "";

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE); // The password can appear at any time.
        RelayService r = RelayService.running;
        if (!AddDeviceActivity.ready(r)) { finish(); return; }
        generation = r.generation();
        secret = r.pass;
        RelaySettings o = r.options;
        heading(tr("Wi-Fi password and addresses", "Wi-Fi 암호와 주소"));
        String root = "http://" + r.address + ":" + o.port + "/";

        copyable(content, tr("Wi-Fi name", "Wi-Fi 이름"), r.ssid, 17, false, 8);
        password = copyable(content, tr("Password", "암호"), HIDDEN, 17, true, 16);
        password.setTag(secret);
        LinearLayout line = (LinearLayout) password.getParent().getParent();
        show = icon(line, R.drawable.ic_show, tr("Show password", "암호 보기"), v -> reveal(HIDDEN.contentEquals(password.getText())));
        line.removeView(show);
        line.addView(show, 1);
        if (o.discovery && r.discoveryReady) oneLine(copyable(content, tr("Phone code", "휴대폰 코드"), r.fingerprint, 22, false, 16), 22, 30);
        // Without discovery a web approval would come first and leave the laptop with the web only.
        if (o.extended && !o.discovery) text(content, tr("For a laptop, choose Manual laptop access before you allow the web.",
                "노트북이면 웹을 승인하기 전에 ‘노트북 수동 승인’을 누르세요."), 16, ink, false, 16);

        LinearLayout get = section(tr("Get zRelay for the laptop", "노트북에 zRelay 설치"));
        copyable(content, tr("Open in the laptop’s browser", "노트북 브라우저에서 열기"), root, 17, false, 12);
        if (r.catalog().available()) button(content, tr("Verify Connect download", "Connect 다운로드 검증"), v -> verify(r));

        String web = tr("Browser only, no app", "앱 없이 브라우저만");
        info(section(web), web, () -> tr(
                "Enter the automatic address, or the server and port.\n\nMac: System Settings → Network → Wi-Fi → Details → Proxies\n\nWindows: Settings → Network & internet → Proxy\n\nPut the old setting back when you finish.",
                "자동 구성 주소를 넣거나 서버와 포트를 넣으세요.\n\nMac: 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시\n\nWindows: 설정 → 네트워크 및 인터넷 → 프록시\n\n다 쓰면 원래 설정으로 되돌리세요."));
        copyable(content, tr("Automatic setup address (PAC)", "자동 프록시 구성 주소(PAC)"), root + "proxy.pac", 17, false, 0);
        copyable(content, tr("Proxy server", "프록시 서버"), r.address, 17, false, 16);
        copyable(content, tr("Proxy port", "프록시 포트"), String.valueOf(o.port), 17, false, 16);
        if (o.extended) copyable(content, tr("Command line", "명령줄"), "zrelay-connect -relay " + r.address + ":" + o.port, 15, false, 16);

        if (saved == null && getIntent().getBooleanExtra(DOWNLOAD, false)) scroll.post(() -> scroll.scrollTo(0, get.getTop()));
    }

    private LinearLayout section(String title) {
        LinearLayout line = row(content, false, 28);
        line.setMinimumHeight(dp(48));
        text(line, title, 18, ink, true, 0);
        return line;
    }

    private void reveal(boolean on) {
        clock.removeCallbacks(hide);
        password.setText(on ? secret : HIDDEN);
        show.setContentDescription(on ? tr("Hide password", "암호 숨기기") : tr("Show password", "암호 보기"));
        if (on) clock.postDelayed(hide, 20_000);
    }

    private void verify(RelayService r) {
        Sheet s = new Sheet(tr("Which ZIP did you download?", "어떤 ZIP을 받았나요?"));
        for (String os : new String[]{"macos", "windows", "linux"}) for (String cpu : new String[]{"arm64", "amd64"}) {
            ConnectDownloads.File file = r.catalog().archive(os, cpu);
            if (file != null) item(s.body, breakable(file.name), "", v -> checksum(file, os));
        }
        s.close();
        s.show();
    }

    private void checksum(ConnectDownloads.File file, String os) {
        Sheet s = new Sheet(tr("Compare the checksum", "체크섬 비교"));
        text(s.body, tr("Run this in your download folder. Open the ZIP only if all 64 digits match.",
                "받은 폴더에서 이 명령을 실행하세요. 64자리가 모두 같을 때만 ZIP을 여세요."), 16, ink, false, 12);
        String command = (os.equals("windows") ? "Get-FileHash -Algorithm SHA256 " : os.equals("macos") ? "shasum -a 256 " : "sha256sum ") + file.name;
        copyable(s.body, tr("Command", "명령"), command, 14, false, 16);
        copyable(s.body, "SHA-256", file.sha256.replaceAll("(.{16})(?=.)", "$1\n"), 17, false, 16).setTag(file.sha256);
        s.close();
        s.show();
    }

    @Override protected void onResume() {
        super.onResume();
        clock.removeCallbacks(watch);
        watch.run();
    }

    @Override protected void onPause() {
        clock.removeCallbacks(watch);
        if (password != null) reveal(false);
        super.onPause();
    }

    @Override protected void onDestroy() {
        clock.removeCallbacksAndMessages(null);
        super.onDestroy();
    }
}
