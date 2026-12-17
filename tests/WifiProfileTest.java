package ai.twolab.relay;

import java.security.GeneralSecurityException;
import java.util.Arrays;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;

public final class WifiProfileTest {
    private static void reject(byte[] bytes, String name, SecretKey key) {
        try {
            WifiProfile.open(bytes, name, key);
            throw new AssertionError("Invalid credentials accepted");
        } catch (GeneralSecurityException expected) {}
    }

    public static void main(String[] args) throws Exception {
        KeyGenerator generator = KeyGenerator.getInstance("AES");
        generator.init(256);
        SecretKey key = generator.generateKey();
        String name = WifiProfile.newName();
        String password = WifiProfile.newPassword();
        assert name.matches("DIRECT-[A-Z0-9]{2}-zRelay-[A-Z0-9]{4}");
        assert name.equals(WifiProfile.directName(name));
        assert "DIRECT-zR-Desk".equals(WifiProfile.directName("Desk"));
        String max = WifiProfile.directName("abcdefghijklmnopqrstuvwxyz012345");
        assert max.length() == 32 && max.equals(WifiProfile.directName(max));
        assert password.matches("[a-zA-Z0-9]{16}");
        byte[] saved = WifiProfile.seal(password, name, key);
        assert password.equals(WifiProfile.open(saved.clone(), name, key));
        assert password.equals(WifiProfile.open(saved.clone(), name, key));
        assert !Arrays.equals(saved, WifiProfile.seal(password, name, key));
        reject(saved, name + "x", key);
        reject(saved, name, generator.generateKey());
        reject(new byte[27], name, key);
        saved[12] ^= 1;
        reject(saved, name, key);
        System.out.println("WifiProfileTest PASS");
    }
}
