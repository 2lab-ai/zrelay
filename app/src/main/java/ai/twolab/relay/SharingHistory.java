package ai.twolab.relay;

import android.content.Context;
import android.content.SharedPreferences;
import android.hardware.display.DisplayManager;
import android.os.Build;
import android.os.PowerManager;
import android.view.Display;
import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;
import java.util.concurrent.Executor;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.function.BooleanSupplier;
import java.util.function.Consumer;

/** Private service events only. No request payloads, destinations, network names or client IDs. */
final class SharingHistory {
    private SharingHistory() {}
    private static final int LIMIT = 10;
    // Serialize writes, reads and user-initiated clears off both UI and relay threads.
    private static final Executor IO = new ThreadPoolExecutor(0, 1, 10, TimeUnit.SECONDS,
            new LinkedBlockingQueue<>(), task -> {
                Thread t = new Thread(task, "zRelay-history");
                t.setDaemon(true);
                return t;
            });

    private static SharedPreferences store(Context app) {
        return app.getSharedPreferences("sharing_history", Context.MODE_PRIVATE);
    }

    /** Call with fixed, non-identifying labels only. Do not pass exception messages. */
    static void record(Context context, String en, String ko) {
        if (en == null || ko == null || en.length() > 180 || ko.length() > 180) return;
        Context app = context.getApplicationContext();
        long now = System.currentTimeMillis();
        IO.execute(() -> {
            try {
                Snapshot power = new Snapshot(app);
                String date = new SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.ROOT).format(new Date(now));
                SharedPreferences p = store(app);
                SharedPreferences.Editor edit = p.edit();
                for (String lang : new String[]{"en", "ko"}) {
                    boolean korean = lang.equals("ko");
                    for (int i = LIMIT - 1; i > 0; --i)
                        edit.putString(lang + i, p.getString(lang + (i - 1), null));
                    edit.putString(lang + 0, date + "\n" + (korean ? ko : en) + "\n" + power.text(korean, true));
                }
                edit.commit();
            } catch (RuntimeException | LinkageError ignored) {
                // A missing system service or storage failure must never interrupt sharing.
            }
        });
    }

    static void recent(Context context, boolean ko, Consumer<String> callback) {
        Context app = context.getApplicationContext();
        IO.execute(() -> {
            StringBuilder rows = new StringBuilder();
            try {
                SharedPreferences p = store(app);
                for (int i = 0; i < LIMIT; ++i) {
                    String row = p.getString((ko ? "ko" : "en") + i, null);
                    if (row == null) break;
                    if (i != 0) rows.append("\n\n");
                    rows.append(row);
                }
            } catch (RuntimeException ignored) {
                app.getMainExecutor().execute(() -> callback.accept(null));
                return;
            }
            app.getMainExecutor().execute(() -> callback.accept(rows.toString()));
        });
    }

    static void clear(Context context, Consumer<Boolean> callback) {
        Context app = context.getApplicationContext();
        IO.execute(() -> {
            boolean ok;
            try { ok = store(app).edit().clear().commit(); }
            catch (RuntimeException ignored) { ok = false; }
            boolean success = ok;
            app.getMainExecutor().execute(() -> callback.accept(success));
        });
    }

    static void current(Context context, boolean ko, Consumer<String> callback) {
        Context app = context.getApplicationContext();
        IO.execute(() -> {
            String status = new Snapshot(app).text(ko, false);
            app.getMainExecutor().execute(() -> callback.accept(status));
        });
    }

    private static Boolean query(BooleanSupplier flag) {
        try { return flag.getAsBoolean(); }
        catch (RuntimeException | LinkageError unavailable) { return null; }
    }

    private static final class Snapshot {
        int screen = Display.STATE_UNKNOWN;
        Boolean idle, light, saver, exempt, standby, standbyExempt;

        Snapshot(Context app) {
            try {
                DisplayManager dm = app.getSystemService(DisplayManager.class);
                Display display = dm == null ? null : dm.getDisplay(Display.DEFAULT_DISPLAY);
                if (display != null) screen = display.getState();
            } catch (RuntimeException ignored) {}
            PowerManager pm;
            try { pm = app.getSystemService(PowerManager.class); }
            catch (RuntimeException ignored) { return; }
            if (pm == null) return;
            idle = query(pm::isDeviceIdleMode);
            saver = query(pm::isPowerSaveMode);
            exempt = query(() -> pm.isIgnoringBatteryOptimizations(app.getPackageName()));
            if (Build.VERSION.SDK_INT >= 33) {
                light = query(() -> pm.isDeviceLightIdleMode());
                standby = query(() -> pm.isLowPowerStandbyEnabled());
                // When disabled, this API also returns true. That is not proof of an exemption.
                if (Boolean.TRUE.equals(standby) && Build.VERSION.SDK_INT >= 34)
                    standbyExempt = query(() -> pm.isExemptFromLowPowerStandby());
            }
        }

        private String flag(Boolean state, boolean ko) {
            return state == null ? "?" : state ? (ko ? "켜짐" : "on") : (ko ? "꺼짐" : "off");
        }

        String text(boolean ko, boolean event) {
            StringBuilder b = new StringBuilder();
            if (event) {
                b.append(ko ? "화면 " : "Screen ");
                switch (screen) {
                    case Display.STATE_ON: b.append(ko ? "켜짐" : "on"); break;
                    case Display.STATE_OFF: b.append(ko ? "꺼짐" : "off"); break;
                    case Display.STATE_DOZE:
                    case Display.STATE_DOZE_SUSPEND: b.append(ko ? "대기" : "ambient"); break;
                    default: b.append("?");
                }
                b.append(" · Doze ").append(Boolean.TRUE.equals(idle) ? (ko ? "켜짐" : "on")
                        : Boolean.TRUE.equals(light) ? (ko ? "약함" : "light") : flag(idle, ko)).append(" · ");
            }
            b.append(ko ? "절전 " : "Battery Saver ").append(flag(saver, ko));
            b.append(" · ").append(ko ? "최적화 제외 " : "Optimization exemption ").append(flag(exempt, ko));
            if (standby != null) {
                b.append("\n").append(ko ? "저전력 대기 설정 " : "Low Power Standby ").append(flag(standby, ko));
                if (standbyExempt != null)
                    b.append(" · ").append(ko ? "앱 예외 " : "App exemption ").append(flag(standbyExempt, ko));
            }
            return b.toString();
        }
    }
}
