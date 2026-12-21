package ai.twolab.relay;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.Application;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;
import java.util.Arrays;
import java.util.HashSet;
import java.util.Set;
import java.util.function.BooleanSupplier;

/** Guest setup is local to the foreground screen. It never grants access or starts sharing. */
final class GuestAccess {
    private GuestAccess() {}

    private static boolean ready(RelayService r) {
        return r != null && RelayService.running == r && !r.checking() && r.remainingBytes() != 0 &&
                !r.address.isEmpty() && !r.ssid.isEmpty() && !r.pass.isEmpty();
    }

    static void showJoin(MainActivity owner, RelayService r) { showCode(owner, r, false); }

    static void showGuest(MainActivity owner, RelayService r) { showCode(owner, r, true); }

    private static void showCode(MainActivity owner, RelayService r, boolean guest) {
        if (!ready(r)) {
            Toast.makeText(owner, owner.tr("Check the private Wi-Fi status and data limit.",
                    "전용 Wi-Fi 상태와 데이터 한도를 확인하세요."), Toast.LENGTH_SHORT).show();
            return;
        }
        int generation = r.generation(), port = r.options.port;
        String host = r.address, name = r.ssid, password = r.pass;
        ScrollView scroll = new ScrollView(owner);
        LinearLayout content = new LinearLayout(owner);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(owner.dp(22), owner.dp(12), owner.dp(22), owner.dp(10));
        scroll.addView(content);
        if (guest) {
            owner.text(content, owner.tr("Scan with the other phone and join. No app needed. Web access requires a proxy.",
                    "다른 휴대폰으로 스캔해 연결하세요. 앱 설치 없이 웹을 쓰려면 프록시 설정이 필요해요."),
                    14, owner.ink, false, 0);
            owner.text(content, owner.tr("Proxy host  ", "프록시 서버  ") + host +
                    owner.tr("   Port  ", "   포트  ") + port, 16, owner.ink, true, 8)
                    .setTextDirection(View.TEXT_DIRECTION_LTR);
        }
        QrView qr = new QrView(owner, guest);
        content.addView(qr, new LinearLayout.LayoutParams(-1, -2));
        TextView ssid = owner.text(content, name, 16, owner.ink, true, 8);
        ssid.setGravity(Gravity.CENTER);
        ssid.setTextDirection(View.TEXT_DIRECTION_LTR);
        TextView hint = owner.text(content, owner.tr(
                "Waiting for the phone identity. You can also join with the Wi-Fi password on the main screen.",
                "휴대폰의 공개키를 확인하고 있어요. 첫 화면에 있는 Wi-Fi 암호로도 연결할 수 있어요."), 13, owner.muted, false, 6);
        if (guest) {
            owner.text(content, owner.tr(
                    "Stay connected even if Android says “No internet.” Edit this Wi-Fi network, choose Proxy → Manual, enter the host and port above, then save.",
                    "‘인터넷 없음’이 떠도 연결을 유지하세요. 이 Wi-Fi의 세부 설정에서 프록시 → 수동을 선택하고 위 서버와 포트를 입력해 저장하세요."),
                    14, owner.ink, false, 12);
            owner.text(content, owner.tr(
                    "Open a website. Match the other phone’s Wi-Fi IP with the request here, approve it and reload the site if needed.",
                    "웹사이트를 여세요. 다른 휴대폰의 Wi-Fi IP와 여기 표시된 요청의 IP가 같으면 승인하세요. 필요하면 페이지를 새로고침하세요."),
                    14, owner.ink, false, 10);
            owner.text(content, owner.tr("Optional setup page", "연결 안내 페이지 · 선택"), 15, owner.ink, true, 16);
            value(owner, content, WifiJoinQr.localUrl(host, port, "/guest"));
            owner.text(content, owner.tr(
                    "If this Wi-Fi supports Proxy Auto-Config, you can save this PAC URL instead of entering the host and port.",
                    "Wi-Fi 설정에 ‘프록시 자동 구성’이 있으면 서버와 포트 대신 아래 PAC 주소를 저장해도 돼요."),
                    13, owner.muted, false, 10);
            value(owner, content, WifiJoinQr.localUrl(host, port, "/proxy.pac"));
            owner.text(content, owner.tr(
                    "Only apps that use the proxy can browse. Restore the previous proxy setting when finished.",
                    "이 프록시를 사용하는 앱에서만 웹을 이용할 수 있어요. 사용 후 기존 프록시 설정으로 되돌리세요."),
                    13, owner.muted, false, 12);
        } else if (r.options.allApps()) {
            owner.text(content, owner.tr(
                    "Scan in zRelay on your Mac. Match the Mac device code and IP before approving the request here.",
                    "Mac의 zRelay에서 스캔하세요. Mac 기기 코드와 IP가 일치할 때만 여기서 승인하세요."),
                    14, owner.ink, false, 12);
        }

        String title = guest ? owner.tr("Other phone · Wi-Fi QR", "다른 휴대폰 · Wi-Fi QR")
                : owner.tr("Join private Wi-Fi", "전용 Wi-Fi 연결");
        AlertDialog dialog = new AlertDialog.Builder(owner)
                .setTitle(title)
                .setView(scroll)
                .setPositiveButton(owner.tr("Close", "닫기"), null).create();
        dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        Set<String> pending = guest ? pendingGuests(r) : null;
        show(owner, dialog, () -> {
            if (!ready(r) || generation != r.generation() || port != r.options.port ||
                    !host.equals(r.address) || !name.equals(r.ssid) || !password.equals(r.pass)) return false;
            if (guest) {
                Set<String> current = pendingGuests(r);
                if (!pending.containsAll(current)) {
                    owner.render();
                    return false;
                }
                pending.retainAll(current);
            }
            return qr.refresh(owner, r, hint);
        }, qr);
    }

    // A new request should reveal the normal approval controls. Never grant access from a scan.
    private static Set<String> pendingGuests(RelayService r) {
        Set<String> pending = new HashSet<>();
        for (NetworkPolicy.Client client : r.clients())
            if (client.mac == null && client.needsApproval()) pending.add(client.ip);
        return pending;
    }

    private static void value(MainActivity owner, LinearLayout content, String value) {
        TextView text = owner.text(content, value, 15, owner.ink, true, 4);
        text.setTypeface(Typeface.MONOSPACE);
        text.setTextDirection(View.TEXT_DIRECTION_LTR);
    }

    private static void show(MainActivity owner, AlertDialog dialog, BooleanSupplier valid, QrView qr) {
        if (!owner.resumed || owner.isFinishing() || owner.isDestroyed() || !valid.getAsBoolean()) return;
        Application.ActivityLifecycleCallbacks lifecycle = new Application.ActivityLifecycleCallbacks() {
            public void onActivityPaused(Activity activity) { dialog.dismiss(); }
            public void onActivityDestroyed(Activity activity) { dialog.dismiss(); }
            public void onActivityStarted(Activity activity) {}
            public void onActivityResumed(Activity activity) {}
            public void onActivityStopped(Activity activity) {}
            public void onActivityCreated(Activity activity, Bundle state) {}
            public void onActivitySaveInstanceState(Activity activity, Bundle state) {}
        };
        Runnable check = new Runnable() {
            @Override public void run() {
                if (!dialog.isShowing()) return;
                if (!valid.getAsBoolean()) dialog.dismiss();
                else owner.clock.postDelayed(this, 250);
            }
        };
        dialog.setOnDismissListener(ignored -> {
            owner.clock.removeCallbacks(check);
            owner.unregisterActivityLifecycleCallbacks(lifecycle);
            qr.clear();
        });
        dialog.show();
        owner.registerActivityLifecycleCallbacks(lifecycle);
        owner.clock.postDelayed(check, 250);
    }

    // Integer pixels per module, a four-module white border, no bitmap, file or network.
    private static final class QrView extends View {
        private boolean[][] modules;
        private String pin;
        private final Paint ink = new Paint();
        private final int maxSide;

        private final boolean guest;

        QrView(MainActivity owner, boolean guest) {
            super(owner);
            this.guest = guest;
            setVisibility(GONE);
            maxSide = owner.dp(guest ? 230 : 280);
            ink.setColor(Color.BLACK);
            setForceDarkAllowed(false);
            setSaveEnabled(false);
            setContentDescription(owner.tr("Wi-Fi QR code", "Wi-Fi 연결 QR 코드"));
        }

        // Keep manual setup visible until the signing identity arrives.
        boolean refresh(MainActivity owner, RelayService r, TextView hint) {
            String next = guest ? "" : WifiJoinQr.identity(r.options.discovery, r.discoveryReady, r.fullFingerprint);
            if (pin != null) return pin.equals(next);
            if (next == null) {
                if (r.discoveryFailed) hint.setText(owner.tr(
                        "Phone identification failed. Restart sharing to connect your Mac.",
                        "휴대폰을 확인할 수 없어요. Mac을 연결하려면 공유를 다시 시작하세요."));
                return true;
            }
            pin = next;
            try {
                modules = WifiJoinQr.encode(guest ? WifiJoinQr.guestPayload(r.ssid, r.pass)
                        : WifiJoinQr.payload(r.ssid, r.pass, pin));
                hint.setText(owner.tr("This code includes the Wi-Fi password. Only show it to a trusted device.",
                        "QR에 Wi-Fi 암호가 들어 있어요. 신뢰하는 기기에만 보여 주세요."));
                setVisibility(VISIBLE);
            } catch (IllegalArgumentException | IllegalStateException invalid) {
                hint.setText(owner.tr("QR unavailable. Use the Wi-Fi name and password on the main screen.",
                        "QR을 표시할 수 없어요. 첫 화면의 Wi-Fi 이름과 암호로 연결하세요."));
            }
            return true;
        }
        @Override protected void onMeasure(int widthSpec, int heightSpec) {
            int width = MeasureSpec.getSize(widthSpec);
            setMeasuredDimension(width, resolveSize(Math.min(width, maxSide), heightSpec));
        }

        @Override protected void onDraw(Canvas canvas) {
            int side = modules.length;
            int cell = Math.min(getWidth(), getHeight()) / (side + 8);
            int left = (getWidth() - side * cell) / 2, top = (getHeight() - side * cell) / 2;
            canvas.drawColor(Color.WHITE);
            for (int row = 0; row < side; row++) for (int col = 0; col < side; col++) {
                if (!modules[row][col]) continue;
                int x = left + col * cell, y = top + row * cell;
                canvas.drawRect(x, y, x + cell, y + cell, ink);
            }
        }

        void clear() {
            if (modules != null) for (boolean[] row : modules) Arrays.fill(row, false);
            invalidate();
        }
    }
}
