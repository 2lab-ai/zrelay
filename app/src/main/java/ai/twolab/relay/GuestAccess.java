package ai.twolab.relay;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.Application;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.ActivityInfo;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.os.Bundle;
import android.provider.Settings;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;
import java.util.Arrays;
import java.util.function.BooleanSupplier;

/** Guest setup is local to the foreground screen. It never grants access or starts sharing. */
final class GuestAccess {
    private GuestAccess() {}

    static void showHotspot(MainActivity owner) {
        if (!idle(owner)) return;
        AlertDialog dialog = new AlertDialog.Builder(owner)
                .setTitle(owner.tr("Android Wi-Fi hotspot", "Android 모바일 핫스팟"))
                .setMessage(owner.tr(
                        "For internet across the other phone’s apps, turn on mobile data and open Hotspot & tethering in Settings. Enable a password-protected Wi-Fi hotspot. Join it on the other phone using Android’s password or QR code.\n\n" +
                        "Android manages access and shutdown. Anyone with the password may join without zRelay approval. zRelay cannot limit, meter or stop this traffic. Carrier charges and tethering limits may apply.\n\n" +
                        "To check the connection, turn off mobile data on the other phone and open a website. Turn the hotspot off in Settings when finished.",
                        "다른 휴대폰의 모든 앱에서 인터넷을 쓰려면 이 휴대폰의 모바일 데이터를 켜고 설정에서 ‘핫스팟’을 찾으세요. 암호가 있는 모바일 핫스팟을 켜고 다른 휴대폰에서 Android가 표시한 암호나 QR 코드로 연결하세요.\n\n" +
                        "Android가 연결과 종료를 관리합니다. 암호를 아는 기기는 zRelay 승인 없이 연결할 수 있어요. zRelay에서 사용량을 집계하거나 제한하고 차단할 수 없습니다. 통신사 요금과 테더링 한도가 적용될 수 있어요.\n\n" +
                        "다른 휴대폰의 모바일 데이터를 끄고 웹사이트를 열어 확인하세요. 사용 후에는 설정에서 핫스팟을 끄세요."))
                .setNegativeButton(owner.tr("Cancel", "취소"), null)
                .setPositiveButton(owner.tr("Open settings", "설정 열기"), (d, w) -> {
                    if (idle(owner)) openHotspotSettings(owner);
                }).create();
        show(owner, dialog, () -> idle(owner), null);
    }

    private static boolean idle(MainActivity owner) {
        return RelayService.running == null && owner.start.isEnabled() && owner.allApps.isEnabled();
    }

    private static void openHotspotSettings(MainActivity owner) {
        // Android exposes different settings screens on different devices. Never launch a
        // third-party handler or send it a network name, credential or other session data.
        PackageManager pm = owner.getPackageManager();
        String[] actions = {"android.settings.WIFI_TETHER_SETTINGS", "android.settings.TETHER_SETTINGS",
                Settings.ACTION_WIRELESS_SETTINGS, Settings.ACTION_SETTINGS};
        for (String action : actions) {
            Intent intent = new Intent(action);
            try {
                for (ResolveInfo result : pm.queryIntentActivities(intent,
                        PackageManager.MATCH_DEFAULT_ONLY | PackageManager.MATCH_SYSTEM_ONLY)) {
                    ActivityInfo activity = result.activityInfo;
                    if (activity == null || !activity.exported || !activity.enabled) continue;
                    if (activity.permission != null &&
                            owner.checkSelfPermission(activity.permission) != PackageManager.PERMISSION_GRANTED) continue;
                    if (!idle(owner)) return;
                    try {
                        owner.startActivity(new Intent(intent).setClassName(activity.packageName, activity.name));
                        return;
                    } catch (ActivityNotFoundException | SecurityException ignored) {
                        // An OEM setting or management policy can change between resolve and launch.
                    }
                }
            } catch (SecurityException ignored) { /* Try the next system screen. */ }
        }
        Toast.makeText(owner, owner.tr("Open Android Settings and search for “hotspot”.",
                "Android 설정을 열고 ‘핫스팟’을 검색하세요."), Toast.LENGTH_LONG).show();
    }

    private static boolean ready(RelayService r) {
        return r != null && RelayService.running == r && !r.checking() && r.remainingBytes() != 0 &&
                !r.address.isEmpty() && !r.ssid.isEmpty() && !r.pass.isEmpty();
    }

    private static String identity(RelayService r) {
        return WifiJoinQr.identity(r.options.discovery, r.discoveryReady, r.fullFingerprint);
    }

    static void showJoin(MainActivity owner, RelayService r) {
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
        QrView qr = new QrView(owner);
        content.addView(qr, new LinearLayout.LayoutParams(-1, -2));
        TextView ssid = owner.text(content, name, 16, owner.ink, true, 8);
        ssid.setGravity(Gravity.CENTER);
        ssid.setTextDirection(View.TEXT_DIRECTION_LTR);
        TextView hint = owner.text(content, owner.tr(
                "Waiting for the phone identity. You can also join with the Wi-Fi password on the main screen.",
                "휴대폰의 공개키를 확인하고 있어요. 첫 화면에 있는 Wi-Fi 암호로도 연결할 수 있어요."), 13, owner.muted, false, 6);
        if (r.options.allApps())
            owner.text(content, owner.tr("On Mac, scan in zRelay and check the approval request here.",
                    "Mac의 zRelay에서 스캔한 뒤 이 휴대폰에서 승인 요청을 확인하세요."), 14, owner.ink, false, 12);
        owner.text(content, owner.tr("Another phone · Web only", "다른 휴대폰 · 웹 전용"), 17, owner.ink, true, 18);
        owner.text(content, owner.tr("1   Scan with the other phone’s camera. Stay on this private Wi-Fi even if it says “No internet.”",
                "1   다른 휴대폰의 카메라로 스캔하세요. ‘인터넷 없음’이 떠도 전용 Wi-Fi 연결을 유지하세요."), 14, owner.ink, false, 8);
        owner.text(content, owner.tr("2   Open this address on that phone. Close this dialog, compare the IPs and approve the matching request here.",
                "2   다른 휴대폰에서 아래 주소를 여세요. 이 창을 닫고 두 화면의 IP가 같은지 확인한 뒤 여기서 승인하세요."), 14, owner.ink, false, 10);
        value(owner, content, "http://" + host + ":" + port + "/");
        owner.text(content, owner.tr("3   On the other phone, edit this Wi-Fi network. Set Proxy to Manual and save.",
                "3   다른 휴대폰에서 이 Wi-Fi의 세부 설정을 여세요. 프록시를 ‘수동’으로 설정하고 저장하세요."), 14, owner.ink, false, 10);
        LinearLayout address = owner.block(content, owner.soft, 10);
        owner.text(address, owner.tr("Proxy host", "프록시 서버"), 13, owner.muted, false, 0);
        value(owner, address, host);
        owner.text(address, owner.tr("Port", "포트"), 13, owner.muted, false, 10);
        value(owner, address, Integer.toString(port));
        owner.text(content, owner.tr("Only apps that use this proxy can browse. Restore the previous proxy setting afterwards. For all apps, stop sharing and use Android’s hotspot.",
                "프록시를 따르는 앱에서만 웹을 이용할 수 있어요. 사용 후 프록시 설정을 원래대로 돌려놓으세요. 모든 앱에서 인터넷을 쓰려면 공유를 종료하고 Android 핫스팟을 이용하세요."), 13, owner.muted, false, 14);

        AlertDialog dialog = new AlertDialog.Builder(owner)
                .setTitle(owner.tr("Join private Wi-Fi", "전용 Wi-Fi 연결"))
                .setView(scroll)
                .setPositiveButton(owner.tr("Close", "닫기"), null).create();
        dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        show(owner, dialog, () -> ready(r) && generation == r.generation() && port == r.options.port &&
                host.equals(r.address) && name.equals(r.ssid) && password.equals(r.pass) &&
                qr.refresh(owner, r, hint), qr);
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
            if (qr != null) qr.clear();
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

        QrView(MainActivity owner) {
            super(owner);
            setVisibility(GONE);
            maxSide = owner.dp(280);
            ink.setColor(Color.BLACK);
            setForceDarkAllowed(false);
            setSaveEnabled(false);
            setContentDescription(owner.tr("Wi-Fi QR code", "Wi-Fi 연결 QR 코드"));
        }

        // Keep manual setup visible until the signing identity arrives.
        boolean refresh(MainActivity owner, RelayService r, TextView hint) {
            String next = identity(r);
            if (pin != null) return pin.equals(next);
            if (next == null) {
                if (r.discoveryFailed) hint.setText(owner.tr(
                        "Phone identification failed. Restart sharing for Mac or use the manual web proxy below.",
                        "휴대폰을 확인할 수 없어요. Mac 연결은 공유를 다시 열고, 웹만 사용하려면 아래 수동 프록시를 확인하세요."));
                return true;
            }
            pin = next;
            try {
                modules = WifiJoinQr.encode(WifiJoinQr.payload(r.ssid, r.pass, pin));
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
