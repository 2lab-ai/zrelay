package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.SecureRandom;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/** ASCII names fit the 32-byte SSID limit. Authenticate the saved name with its password. */
final class WifiProfile {
    private WifiProfile() {}

    static String directName(String name) {
        if (name.matches("DIRECT-[a-zA-Z0-9]{2}.*")) return name;
        String full = "DIRECT-zR-" + name;
        return full.substring(0, Math.min(32, full.length()));
    }

    private static String randomText(String alphabet, int size) {
        SecureRandom random = new SecureRandom();
        StringBuilder out = new StringBuilder(size);
        for (int i = 0; i < size; i++) out.append(alphabet.charAt(random.nextInt(alphabet.length())));
        return out.toString();
    }

    static String newName() { return "DIRECT-" + randomText("ABCDEFGHJKLMNPQRSTUVWXYZ23456789", 2) + "-zRelay-" + randomText("ABCDEFGHJKLMNPQRSTUVWXYZ23456789", 4); }
    static String newPassword() {
        return randomText("abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789", 16);
    }

    static byte[] seal(String pass, String name, SecretKey key) throws GeneralSecurityException {
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE, key);
        cipher.updateAAD(name.getBytes(StandardCharsets.UTF_8));
        byte[] iv = cipher.getIV();
        if (iv.length != 12) throw new GeneralSecurityException();
        byte[] data = cipher.doFinal(pass.getBytes(StandardCharsets.UTF_8));
        byte[] all = Arrays.copyOf(iv, iv.length + data.length);
        System.arraycopy(data, 0, all, iv.length, data.length);
        return all;
    }

    static String open(byte[] all, String name, SecretKey key) throws GeneralSecurityException {
        if (all.length < 28) throw new GeneralSecurityException();
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(128, all, 0, 12));
        cipher.updateAAD(name.getBytes(StandardCharsets.UTF_8));
        return new String(cipher.doFinal(all, 12, all.length - 12), StandardCharsets.UTF_8);
    }
}
