package ai.twolab.relay;

import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

/** Names, addresses and ports for setups that a QR code cannot do. Reached only by a tap. */
public final class DetailsActivity extends RelayScreen {
    static final String SHOW = "ai.twolab.relay.SHOW";
    static final int DOWNLOAD = 1, WEB = 2;
    private static final String HIDDEN = "••••••••";
    private final Handler clock = new Handler(Looper.getMainLooper());
    private final Runnable hide = () -> reveal(false);
    private final Runnable watch = new Runnable() {
        @Override public void run() {
            RelayService r = RelayService.running;
            if (!AddDeviceActivity.ready(r) || r.generation() != generation) finish();
            else {
                if (session != null) set(session, about(r));
                clock.postDelayed(this, 1000);
            }
        }
    };
    private int generation;
    private TextView password, session;
    private Button show;
    private String secret = "";

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        RelayService r = RelayService.running;
        if (!AddDeviceActivity.ready(r)) { finish(); return; }
        generation = r.generation();
        secret = r.pass;
        RelaySettings o = r.options;
        heading(tr("Wi-Fi password and addresses", "Wi-Fi 암호와 주소"));
        String root = "http://" + r.address + ":" + o.port + "/";

        LinearLayout wifi = card(tr("Private Wi-Fi", "전용 Wi-Fi"), 2);
        copyable(wifi, tr("Name", "이름"), r.ssid, 17, false, 14);
        password = copyable(wifi, tr("Password", "암호"), HIDDEN, 17, true, 14);
        password.setTag(secret);
        show = button(wifi, tr("Show password", "암호 보기"), soft, ink, v -> reveal(HIDDEN.contentEquals(password.getText())));
        text(wifi, o.randomWifi ? tr("Android chose these for this session only.", "이번 공유에만 쓰는 임시 이름과 암호예요.")
                : tr("The same name and password are used next time.", "다음 공유에도 같은 이름과 암호를 써요."), 14, muted, false, 12);

        LinearLayout laptop = card(tr("Laptop without the QR code", "QR 없이 노트북 연결"), 14);
        lines(laptop, tr("1.  Join the Wi-Fi above. Stay connected if it says “No internet.”\n2.  Open zRelay on the laptop. Windows and Linux ask for the phone code the first time.\n3.  Compare the code and IP here, then tap Allow once. The laptop then shows Connected.",
                "1.  위 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 그대로 두세요.\n2.  노트북에서 zRelay를 여세요. Windows와 Linux는 처음에 휴대폰 코드를 물어요.\n3.  여기서 코드와 IP를 대조하고 ‘한 번 승인’을 누르세요. 노트북에 ‘연결됨’이 표시돼요."));
        if (o.discovery && r.discoveryReady) oneLine(copyable(laptop, tr("Phone code", "휴대폰 코드"), r.fingerprint, 22, false, 16), 22, 30);
        text(laptop, tr("The laptop asks for administrator access to route every app. Windows needs Wintun, Linux needs systemd-resolved.",
                "모든 앱을 연결하려면 노트북에서 관리자 권한을 허용해야 해요. Windows에는 Wintun, Linux에는 systemd-resolved가 필요해요."), 14, muted, false, 14);

        LinearLayout get = card(tr("Get zRelay for the laptop", "노트북에 zRelay 설치"), 14);
        lines(get, tr("1.  Join the Wi-Fi above and open this address in the laptop’s browser.\n2.  Tap Allow web here when the IP matches.\n3.  Download the ZIP for that laptop and check it before you open it.",
                "1.  위 Wi-Fi에 연결하고 노트북 브라우저에서 이 주소를 여세요.\n2.  IP가 같으면 여기서 ‘웹 승인’을 누르세요.\n3.  노트북에 맞는 ZIP을 받고, 열기 전에 검증하세요."));
        copyable(get, tr("Open on your laptop", "노트북 접속 주소"), root, 17, false, 16);
        if (r.catalog().available())
            button(get, tr("Verify Connect download", "Connect 다운로드 검증"), soft, ink, v -> verify(r));

        LinearLayout web = card(tr("Browser only, no app", "앱 없이 브라우저만"), 14);
        lines(web, tr("Join the Wi-Fi above. Enter the address for automatic proxy setup, or the host and port for ",
                "위 Wi-Fi에 연결한 뒤 자동 프록시 구성 주소를 넣거나, 서버와 포트를 직접 넣으세요. 허용: ") + RequestPanel.protocols(o, korean) + ".");
        copyable(web, tr("Automatic setup address (PAC)", "자동 프록시 구성 주소(PAC)"), root + "proxy.pac", 16, false, 16);
        copyable(web, tr("Proxy host", "프록시 서버"), r.address, 17, false, 14);
        copyable(web, tr("Port", "포트"), String.valueOf(o.port), 17, false, 14);
        text(web, tr("Mac: System Settings → Network → Wi-Fi → Details → Proxies.\nWindows: Settings → Network & internet → Proxy.\nPut the old setting back when you finish.",
                "Mac: 시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시\nWindows: 설정 → 네트워크 및 인터넷 → 프록시\n다 쓰면 원래 설정으로 되돌리세요."), 14, muted, false, 14);

        if (o.extended || o.discovery) {
            LinearLayout expert = card(tr("Command line", "명령줄"), 14);
            if (o.extended) {
                text(expert, "zrelay-connect -relay " + r.address + ":" + o.port, 15, ink, true, 12)
                        .setTypeface(android.graphics.Typeface.MONOSPACE);
                text(expert, tr("Add -tcp, -udp or -ping for one connection.", "한 연결만 쓰려면 -tcp, -udp, -ping 중 하나를 붙이세요."), 14, muted, false, 10);
            }
            if (o.discovery) {
                text(expert, tr("If the laptop does not find this phone, add -host " + r.address + ". -system sets the system proxy after you confirm it. Use -restore if Connect closed without putting it back.",
                        "노트북이 이 휴대폰을 찾지 못하면 -host " + r.address + "를 붙이세요. -system은 확인을 받고 시스템 프록시를 설정해요. Connect가 되돌리지 못하고 닫혔으면 -restore를 쓰세요."), 14, muted, false, 10);
                text(expert, tr("On Mac and Windows, -autostart enable starts Connect at login and -autostart disable stops that. A start at login never asks for administrator access. For every app on Windows and Linux, open Connect yourself after login.",
                        "Mac과 Windows에서 -autostart enable은 로그인할 때 Connect를 실행하고 -autostart disable은 해제해요. 로그인할 때는 관리자 권한을 묻지 않아요. Windows와 Linux에서 모든 앱을 쓰려면 로그인한 뒤 Connect를 직접 여세요."), 14, muted, false, 10);
                if (!o.extended) text(expert, tr("With All apps off, Connect opens a separate Chrome or Edge window. It closes when the connection ends, so save your work first.",
                        "‘모든 앱’을 끄면 Connect가 별도 Chrome 또는 Edge 창을 열어요. 연결이 끝나면 창이 닫히니 먼저 작업을 저장하세요."), 14, ink, false, 10);
            }
            if (!o.discovery) text(expert, tr("Discovery is off. For a matching IP, choose Manual laptop access → Allow all ports before you grant web access.",
                    "자동 검색이 꺼져 있어요. IP가 같으면 웹 승인 전에 노트북 수동 승인 → 모든 포트 허용을 누르세요."), 14, ink, false, 10);
        }

        LinearLayout now = card(tr("This session", "이번 공유"), 14);
        session = text(now, about(r), 14, muted, false, 12);
        int section = getIntent().getIntExtra(SHOW, 0);
        View first = section == DOWNLOAD ? get : web;
        if (section != 0 && saved == null) scroll.post(() -> scroll.scrollTo(0, Math.max(0, first.getTop() - dp(8))));
    }

    private LinearLayout card(String title, int top) {
        LinearLayout box = block(content, surface, top);
        text(box, title, 18, ink, true, 0);
        return box;
    }

    private void lines(LinearLayout box, String value) {
        for (String line : value.split("\n")) text(box, line, 15, ink, false, 10);
    }

    private String about(RelayService r) {
        RelaySettings o = r.options;
        StringBuilder b = new StringBuilder(r.routeLabel()).append("\n").append(r.kernelSummary());
        if (o.discovery) b.append("\n").append(r.wpadListening()
                ? tr("WPAD file served on port 80", "80번 포트에서 WPAD 파일 제공 중")
                : tr("WPAD port 80 is in use. Enter the PAC address instead.", "WPAD용 80번 포트를 쓸 수 없어요. PAC 주소를 직접 입력하세요."));
        b.append("\n").append(o.idleMinutes == 0 ? tr("Approvals last until you block the device or stop sharing.", "차단하거나 공유를 종료할 때까지 승인이 유지돼요.")
                : tr("An approval ends after " + o.idleMinutes + " min without traffic.", o.idleMinutes + "분 동안 통신이 없으면 승인이 끝나요."));
        if (o.stopMinutes > 0) b.append("\n").append(tr("Sharing stops after " + o.stopMinutes + " min.", o.stopMinutes + "분 뒤에 공유가 끝나요."));
        b.append("\n").append(o.keepAwake ? tr("Sharing goes on when this app is closed or the phone is locked.", "앱을 닫거나 휴대폰을 잠가도 공유가 계속돼요.")
                : tr("Sharing goes on when this app is closed. It may stop when the phone is locked.", "앱을 닫아도 공유가 계속돼요. 잠그면 멈출 수 있어요."));
        b.append("\n").append(tr("Usage is the data that zRelay moves for your devices. Your carrier may count differently.", "사용량은 zRelay가 기기 대신 주고받은 데이터예요. 통신사 집계와 다를 수 있어요."));
        if (r.steadyHeld()) b.append("\n").append(tr("Low-latency Wi-Fi requested for the laptop", "노트북을 위해 저지연 Wi-Fi 요청 중"));
        return b.toString();
    }

    private void reveal(boolean on) {
        clock.removeCallbacks(hide);
        // The flag goes up before the text and comes down after it.
        if (on) getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        password.setText(on ? secret : HIDDEN);
        if (!on) getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        show.setText(on ? tr("Hide password", "암호 숨기기") : tr("Show password", "암호 보기"));
        if (on) clock.postDelayed(hide, 20_000);
    }

    private void verify(RelayService r) {
        Sheet s = new Sheet(tr("Which ZIP did you download?", "어떤 ZIP을 받았나요?"));
        for (String os : new String[]{"macos", "windows", "linux"}) for (String cpu : new String[]{"arm64", "amd64"}) {
            ConnectDownloads.File file = r.catalog().archive(os, cpu);
            if (file == null) continue;
            String title = (os.equals("macos") ? "Mac" : os.equals("windows") ? "Windows" : "Linux") + "  ·  "
                    + (cpu.equals("arm64") ? os.equals("macos") ? "Apple silicon" : "ARM64" : os.equals("macos") ? "Intel" : "x64");
            item(s.body, 0, title, breakable(file.name), v -> {
                s.window.dismiss();
                checksum(file, os);
            });
        }
        s.button(tr("Close", "닫기"), false, null);
        s.show();
    }

    private void checksum(ConnectDownloads.File file, String os) {
        Sheet s = new Sheet(tr("Compare the checksum", "체크섬 비교"));
        text(s.body, tr("Run this in your download folder. Open the ZIP only if all 64 digits match.",
                "받은 폴더에서 이 명령을 실행하세요. 64자리가 모두 같을 때만 ZIP을 여세요."), 15, ink, false, 12);
        String command = (os.equals("windows") ? "Get-FileHash -Algorithm SHA256 " : os.equals("macos") ? "shasum -a 256 " : "sha256sum ") + file.name;
        copyable(s.body, tr("Command", "명령"), command, 14, false, 16);
        copyable(s.body, "SHA-256", file.sha256.replaceAll("(.{16})(?=.)", "$1\n"), 17, false, 16).setTag(file.sha256);
        s.button(tr("Done", "완료"), true, null);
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
