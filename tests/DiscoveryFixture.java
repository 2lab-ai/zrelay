package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.spec.ECGenParameterSpec;

/** Generates signed, public test messages in a disposable JVM. The key is never exported. */
public final class DiscoveryFixture {
    private static String sign(DiscoveryProof proof, String nonce) throws Exception {
        byte[] request = ("ZR1 " + nonce).getBytes(StandardCharsets.US_ASCII);
        return new String(proof.reply(request, request.length), StandardCharsets.US_ASCII);
    }

    public static void main(String[] args) throws Exception {
        KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
        generator.initialize(new ECGenParameterSpec("secp256r1"));
        KeyPair phone = generator.generateKeyPair();
        String first = "0123456789abcdef0123456789abcdef";
        String second = "aaaa0000aaaa0000aaaa0000aaaa0000";
        DiscoveryProof active = new DiscoveryProof(phone, "192.168.169.17", 8877, true, false);
        for (String invalid : new String[]{first + "\n", first.substring(1), "X" + first.substring(1)}) {
            try {
                sign(active, invalid);
                throw new AssertionError("Signed malformed challenge");
            } catch (IllegalArgumentException expected) {
                // Only a strictly formed ZR1 challenge may be signed.
            }
        }
        System.out.println(active.code);
        System.out.println(sign(active, first));
        System.out.println(sign(active, second));
        System.out.println(sign(new DiscoveryProof(phone, "192.168.169.17", 8877, false, false), first));
        System.out.println(sign(new DiscoveryProof(phone, "192.0.2.17", 8877, true, false), first));
        DiscoveryProof full = new DiscoveryProof(phone, "192.168.169.17", 8877, true, true);
        System.out.println(sign(new DiscoveryProof(phone, "192.168.169.17", 8877, false, true), first));
        System.out.println(sign(full, first));
        byte[] request = ("ZR1 " + second).getBytes(StandardCharsets.US_ASCII);
        System.out.println(new String(full.reply(request, request.length, "192.168.169.75"), StandardCharsets.US_ASCII));
    }
}
