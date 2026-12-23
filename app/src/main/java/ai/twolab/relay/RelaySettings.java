package ai.twolab.relay;

import android.content.Context;
import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.io.IOException;
import java.security.GeneralSecurityException;
import java.security.KeyStore;
import java.util.Locale;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;

/** The service takes one snapshot per Wi-Fi reservation. Edits affect the next reservation. */
final class RelaySettings {
    private static final String FILE = "relay-preferences";
    private static final String KEY = "zrelay.wifi.v1";
    static final int DISCOVERY_PORT = 48787;
    static final boolean DEFAULT_SPLICE = true;
    static final RelaySettings DEFAULT = new RelaySettings(8787, 0, 0, 0,
            true, true, true, true, false, true, false, "", "",
            LocalProxy.DEFAULT_SESSIONS, DEFAULT_SPLICE, true, false);

    final int port, idleMinutes, stopMinutes, budgetMB, maxSessions;
    final boolean discovery, openPage, http, https, korean, keepAwake, randomWifi, splice, extended;
    // Keep the screen on, dimmed. It works only while sharing.
    final boolean dim;
    final String ssid, passphrase;

    RelaySettings(int port, int idleMinutes, int stopMinutes, int budgetMB,
                  boolean discovery, boolean openPage, boolean http, boolean https, boolean korean, boolean keepAwake, boolean randomWifi,
                  String ssid, String passphrase) {
        this(port, idleMinutes, stopMinutes, budgetMB, discovery, openPage, http, https, korean,
                keepAwake, randomWifi, ssid, passphrase, LocalProxy.DEFAULT_SESSIONS);
    }

    RelaySettings(int port, int idleMinutes, int stopMinutes, int budgetMB,
                  boolean discovery, boolean openPage, boolean http, boolean https, boolean korean,
                  boolean keepAwake, boolean randomWifi, String ssid, String passphrase, int maxSessions) {
        this(port, idleMinutes, stopMinutes, budgetMB, discovery, openPage, http, https, korean,
                keepAwake, randomWifi, ssid, passphrase, maxSessions, DEFAULT_SPLICE, false);
    }

    RelaySettings(int port, int idleMinutes, int stopMinutes, int budgetMB,
                  boolean discovery, boolean openPage, boolean http, boolean https, boolean korean,
                  boolean keepAwake, boolean randomWifi, String ssid, String passphrase, int maxSessions,
                  boolean splice, boolean extended) {
        this(port, idleMinutes, stopMinutes, budgetMB, discovery, openPage, http, https, korean,
                keepAwake, randomWifi, ssid, passphrase, maxSessions, splice, extended, false);
    }

    RelaySettings(int port, int idleMinutes, int stopMinutes, int budgetMB,
                  boolean discovery, boolean openPage, boolean http, boolean https, boolean korean,
                  boolean keepAwake, boolean randomWifi, String ssid, String passphrase, int maxSessions,
                  boolean splice, boolean extended, boolean dim) {
        if (port < 1024 || port > 65535 || port == DISCOVERY_PORT
                || idleMinutes < 0 || idleMinutes > 1440
                || maxSessions < LocalProxy.MIN_SESSIONS || maxSessions > LocalProxy.MAX_SESSIONS
                || stopMinutes < 0 || stopMinutes > 1440
                || budgetMB < 0 || budgetMB > 999999
                || !(http || https)
                || !validWifi(ssid, passphrase)) throw new IllegalArgumentException();
        this.port = port;
        this.maxSessions = maxSessions;
        this.splice = splice;
        this.extended = extended;
        this.idleMinutes = idleMinutes;
        this.stopMinutes = stopMinutes;
        this.budgetMB = budgetMB;
        this.discovery = discovery;
        this.openPage = openPage;
        this.http = http;
        this.https = https;
        this.korean = korean;
        this.keepAwake = keepAwake;
        this.randomWifi = randomWifi;
        this.ssid = ssid;
        this.passphrase = passphrase;
        this.dim = dim;
    }

    static boolean validWifi(String name, String password) {
        return name.isEmpty() && password.isEmpty() ||
                !name.trim().isEmpty() && name.matches("[ -~]{1,32}") &&
                        password.matches("[ -~]{8,63}");
    }

    // The phone's own language until a person chooses one in Settings.
    static boolean isKorean(Context context) {
        return context.getSharedPreferences(FILE, Context.MODE_PRIVATE)
                .getBoolean("korean", "ko".equals(Locale.getDefault().getLanguage()));
    }

    static RelaySettings load(Context context) {
        SharedPreferences p = context.getSharedPreferences(FILE, Context.MODE_PRIVATE);
        // Do not open the keystore or expose the saved password on the UI thread.
        RelaySettings d = DEFAULT;
        // A saved mode may contain only one switch. Do not expand its scope on upgrade.
        boolean defaultMode = !p.contains("discovery") && !p.contains("extended");
        // A partial HTTPS-only profile must not acquire cleartext access.
        boolean https = p.getBoolean("https", d.https);
        boolean http = p.getBoolean("http", p.contains("https") ? !https : d.http);
        int sessions = p.getInt("maxSessions", d.maxSessions);
        // Unversioned profiles saved 128 even when the field was never edited.
        // They cannot distinguish that default from an explicit choice of 128.
        if (sessions == 128 && p.getInt("capacityVersion", 0) == 0)
            sessions = LocalProxy.DEFAULT_SESSIONS;
        return new RelaySettings(p.getInt("port", d.port),
                p.getInt("idle", d.idleMinutes), p.getInt("stop", d.stopMinutes),
                p.getInt("budget", d.budgetMB), p.getBoolean("discovery", defaultMode && d.discovery), p.getBoolean("page", d.openPage),
                http, https, isKorean(context),
                p.getBoolean("keepAwake", d.keepAwake), p.getBoolean("randomWifi", false), "", "",
                sessions, p.getBoolean("splice", d.splice),
                p.getBoolean("extended", defaultMode && d.extended),
                p.getBoolean("dim", d.dim));
    }

    // Store only a versioned consent choice, never the session or its traffic.
    // New optional data flows need fresh consent, even when no OS dialog is needed.
    private int noticeVersion() {
        // Android 13 changes both the permission and the disclosure shown.
        return SharingNotice.version(discovery,http,extended) + (android.os.Build.VERSION.SDK_INT >= 33 ? 10 : 0);
    }

    boolean noticeAccepted(Context context) {
        return context.getSharedPreferences(FILE, Context.MODE_PRIVATE)
                .getInt("sharingNotice", 0) == noticeVersion();
    }

    void acceptNotice(Context context) {
        context.getSharedPreferences(FILE, Context.MODE_PRIVATE).edit()
                .putInt("sharingNotice", noticeVersion()).apply();
    }

    static String storedName(Context context) {
        return context.getSharedPreferences(FILE, Context.MODE_PRIVATE).getString("name", "");
    }

    private static final Object WIFI_LOCK = new Object();

    // Only a running service writes an activation record. It contains no keys or IPs.
    private static final String BOOT = "sessionBoot", READY = "sessionReady", REV = "revision";

    static long revision(Context context) {
        return context.getSharedPreferences(FILE, Context.MODE_PRIVATE).getLong(REV, 0);
    }

    boolean resumable() {
        return SessionRecovery.eligible(keepAwake, randomWifi, budgetMB, stopMinutes);
    }

    static void clearSession(Context context) {
        context.getSharedPreferences(FILE, Context.MODE_PRIVATE).edit().remove(BOOT).remove(READY).apply();
    }

    static void markReady(Context context, long revision, int boot, long now) {
        if (boot < 0) return;
        SharedPreferences p = context.getSharedPreferences(FILE, Context.MODE_PRIVATE);
        if (p.getLong(REV, 0) == revision) {
            p.edit().putInt(BOOT, boot).putLong(READY, now).apply();
            // A concurrent settings edit always wins.
            if (p.getLong(REV, 0) != revision) clearSession(context);
        }
    }

    /** Consume the marker once. Failed attempts must not produce a restart loop. */
    boolean consumeSession(Context context, int boot, long now) {
        SharedPreferences p = context.getSharedPreferences(FILE, Context.MODE_PRIVATE);
        boolean allowed = p.contains("name") && p.contains("sealed") &&
                SessionRecovery.canResume(resumable(), p.getInt(BOOT, -1),
                        boot, p.getLong(READY, -1L), now);
        clearSession(context);
        return allowed;
    }

    /** Worker only. Never replace unreadable credentials with a new network. */
    RelaySettings withStableWifi(Context context) throws GeneralSecurityException, IOException {
        if (randomWifi) return this;
        synchronized (WIFI_LOCK) {
            SharedPreferences p = context.getSharedPreferences(FILE, Context.MODE_PRIVATE);
            final String name;
            final String password;
            if (!p.contains("name") && !p.contains("sealed")) {
                name = WifiProfile.newName();
                password = WifiProfile.newPassword();
                if (!p.edit().putString("name", name).putString("sealed", encrypt(password, name)).commit())
                    throw new IOException("Cannot persist Wi-Fi credentials");
            } else {
                name = p.getString("name", "");
                if (name.isEmpty() || !p.contains("sealed")) throw new GeneralSecurityException();
                try {
                    password = decrypt(p.getString("sealed", ""), name);
                } catch (RuntimeException e) {
                    throw new GeneralSecurityException("Cannot open Wi-Fi credentials", e);
                }
                if (!validWifi(name, password)) throw new GeneralSecurityException();
            }
            return new RelaySettings(port, idleMinutes, stopMinutes, budgetMB,
                    discovery, openPage, http, https, korean, keepAwake, randomWifi, name, password, maxSessions, splice, extended, dim);
        }
    }

    boolean allApps() { return discovery && extended; }

    /** Another revision ends the recovery of the running session. The scope of the next one does not count. */
    private static SharedPreferences.Editor editSettings(Context context, boolean network) {
        SharedPreferences.Editor edit = context.getSharedPreferences(FILE, Context.MODE_PRIVATE).edit().remove(BOOT).remove(READY);
        return network ? edit.putLong(REV, revision(context) + 1) : edit;
    }

    /** True when the open network serves both settings. All apps, the language and the dimmed screen may differ. */
    private boolean sameNetwork(RelaySettings o) {
        return port == o.port && maxSessions == o.maxSessions && idleMinutes == o.idleMinutes && stopMinutes == o.stopMinutes
                && budgetMB == o.budgetMB && splice == o.splice && openPage == o.openPage && http == o.http && https == o.https
                && keepAwake == o.keepAwake && randomWifi == o.randomWifi && ssid.isEmpty();
    }

    // The home switch combines two advanced settings. Turning it off restores
    // the previous selection without touching the saved Wi-Fi or pairing key.
    static RelaySettings setAllApps(Context context, boolean enabled) {
        RelaySettings current = load(context);
        if (current.allApps() == enabled) return current;
        SharedPreferences.Editor edit = editSettings(context, false).remove("sharingNotice");
        if (enabled) {
            edit.putBoolean("restoreDiscovery", current.discovery).putBoolean("restoreExtended", current.extended)
                    .putBoolean("discovery", true).putBoolean("extended", true);
        } else {
            SharedPreferences p = context.getSharedPreferences(FILE, Context.MODE_PRIVATE);
            edit.putBoolean("discovery", p.getBoolean("restoreDiscovery", true))
                    .putBoolean("extended", p.getBoolean("restoreExtended", false))
                    .remove("restoreDiscovery").remove("restoreExtended");
        }
        edit.apply();
        return load(context);
    }

    void save(Context context) throws GeneralSecurityException, IOException {
        SharedPreferences.Editor edit = editSettings(context, !sameNetwork(load(context)))
                .putInt("port", port).putInt("maxSessions", maxSessions).putInt("capacityVersion", 1)
                .putBoolean("splice", splice)
                .putBoolean("extended", extended)
                .putInt("idle", idleMinutes).putInt("stop", stopMinutes)
                .putInt("budget", budgetMB)
                .putBoolean("discovery", discovery).putBoolean("page", openPage)
                .putBoolean("http", http).putBoolean("https", https).putBoolean("korean", korean)
                .putBoolean("keepAwake", keepAwake).putBoolean("randomWifi", randomWifi)
                .putBoolean("dim", dim);
        if (!allApps()) edit.remove("restoreDiscovery").remove("restoreExtended");
        // A saved change to any optional data flow invalidates the previous choice.
        // Restoring that mode before sharing again must not revive the old consent.
        if (!noticeAccepted(context)) edit.remove("sharingNotice");
        // Blank means keep the saved credentials, including on a general settings reset.
        if (ssid.isEmpty()) {
            edit.apply();
            return;
        }
        synchronized (WIFI_LOCK) {
            edit.putString("name", ssid).putString("sealed", encrypt(passphrase, ssid));
            if (!edit.commit()) throw new IOException("Cannot persist Wi-Fi credentials");
        }
    }

    /** The language and the dimmed screen do not touch the connection, so the running session keeps its recovery record. */
    static void saveLanguage(Context context, boolean korean) {
        context.getSharedPreferences(FILE, Context.MODE_PRIVATE).edit().putBoolean("korean", korean).apply();
    }

    static void saveDim(Context context, boolean dim) {
        context.getSharedPreferences(FILE, Context.MODE_PRIVATE).edit().putBoolean("dim", dim).apply();
    }

    private static SecretKey key(boolean create) throws GeneralSecurityException, IOException {
        KeyStore store = KeyStore.getInstance("AndroidKeyStore");
        store.load(null);
        SecretKey existing = (SecretKey) store.getKey(KEY, null);
        if (existing != null) return existing;
        if (!create) throw new GeneralSecurityException();
        KeyGenerator generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        generator.init(new KeyGenParameterSpec.Builder(KEY, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
        return generator.generateKey();
    }

    private static String encrypt(String pass, String name) throws GeneralSecurityException, IOException {
        return Base64.encodeToString(WifiProfile.seal(pass, name, key(true)), Base64.NO_WRAP);
    }

    private static String decrypt(String sealed, String name) throws GeneralSecurityException, IOException {
        return WifiProfile.open(Base64.decode(sealed, Base64.NO_WRAP), name, key(false));
    }
}
