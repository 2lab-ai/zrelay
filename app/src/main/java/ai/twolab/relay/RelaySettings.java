package ai.twolab.relay;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.Build;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.KeyStore;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/** The service takes one snapshot per Wi-Fi reservation. Edits affect the next reservation. */
final class RelaySettings {
    private static final String FILE = "relay-preferences";
    private static final String KEY = "zrelay.wifi.v1";
    static final int DISCOVERY_PORT = 48787;
    static final RelaySettings DEFAULT = new RelaySettings(8787, 15, 0, 0,
            true, true, true, true, false, "", "");

    final int port, idleMinutes, stopMinutes, budgetMB;
    final boolean discovery, openPage, http, https, korean;
    final String ssid, passphrase;

    RelaySettings(int port, int idleMinutes, int stopMinutes, int budgetMB,
                  boolean discovery, boolean openPage, boolean http, boolean https, boolean korean,
                  String ssid, String passphrase) {
        if (port < 1024 || port > 65535 || port == DISCOVERY_PORT
                || idleMinutes < 1 || idleMinutes > 1440
                || stopMinutes < 0 || stopMinutes > 1440
                || budgetMB < 0 || budgetMB > 999999
                || !(http || https)
                || !validWifi(ssid, passphrase)) throw new IllegalArgumentException();
        this.port = port;
        this.idleMinutes = idleMinutes;
        this.stopMinutes = stopMinutes;
        this.budgetMB = budgetMB;
        this.discovery = discovery;
        this.openPage = openPage;
        this.http = http;
        this.https = https;
        this.korean = korean;
        this.ssid = ssid;
        this.passphrase = passphrase;
    }

    static boolean validWifi(String name, String password) {
        return name.isEmpty() && password.isEmpty() ||
                !name.trim().isEmpty() && name.matches("[ -~]{1,32}") &&
                        password.matches("[ -~]{8,63}");
    }

    static boolean customWifiSupported() { return Build.VERSION.SDK_INT >= 37; }

    static boolean isKorean(Context context) {
        return context.getSharedPreferences(FILE, Context.MODE_PRIVATE).getBoolean("korean", false);
    }

    static RelaySettings load(Context context) {
        SharedPreferences p = context.getSharedPreferences(FILE, Context.MODE_PRIVATE);
        String name = customWifiSupported() ? p.getString("name", "") : "";
        String pass = "";
        if (!name.isEmpty()) {
            try {
                pass = decrypt(p.getString("sealed", ""), name);
            } catch (GeneralSecurityException | IOException | RuntimeException ex) {
                // Lost key or unreadable ciphertext. Let Android generate a protected Wi-Fi.
                name = "";
            }
        }
        if (!validWifi(name, pass)) { name = ""; pass = ""; }
        RelaySettings d = DEFAULT;
        return new RelaySettings(p.getInt("port", d.port),
                p.getInt("idle", d.idleMinutes), p.getInt("stop", d.stopMinutes),
                p.getInt("budget", d.budgetMB), p.getBoolean("discovery", d.discovery), p.getBoolean("page", d.openPage),
                p.getBoolean("http", d.http), p.getBoolean("https", d.https), p.getBoolean("korean", false), name, pass);
    }

    void save(Context context) throws GeneralSecurityException, IOException {
        SharedPreferences.Editor edit = context.getSharedPreferences(FILE, Context.MODE_PRIVATE)
                .edit().putInt("port", port)
                .putInt("idle", idleMinutes).putInt("stop", stopMinutes)
                .putInt("budget", budgetMB)
                .putBoolean("discovery", discovery).putBoolean("page", openPage)
                .putBoolean("http", http).putBoolean("https", https).putBoolean("korean", korean);
        if (ssid.isEmpty()) edit.remove("name").remove("sealed");
        else edit.putString("name", ssid).putString("sealed", encrypt(passphrase, ssid));
        edit.apply();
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
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE, key(true));
        cipher.updateAAD(name.getBytes(StandardCharsets.UTF_8));
        byte[] iv = cipher.getIV();
        if (iv.length != 12) throw new GeneralSecurityException();
        byte[] data = cipher.doFinal(pass.getBytes(StandardCharsets.UTF_8));
        byte[] all = Arrays.copyOf(iv, iv.length + data.length);
        System.arraycopy(data, 0, all, iv.length, data.length);
        return Base64.encodeToString(all, Base64.NO_WRAP);
    }

    private static String decrypt(String sealed, String name) throws GeneralSecurityException, IOException {
        byte[] all = Base64.decode(sealed, Base64.NO_WRAP);
        if (all.length < 28) throw new GeneralSecurityException();
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.DECRYPT_MODE, key(false), new GCMParameterSpec(128, all, 0, 12));
        cipher.updateAAD(name.getBytes(StandardCharsets.UTF_8));
        return new String(cipher.doFinal(all, 12, all.length - 12), StandardCharsets.UTF_8);
    }
}
