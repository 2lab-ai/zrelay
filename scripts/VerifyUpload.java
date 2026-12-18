import java.io.InputStream;
import java.nio.file.Path;
import java.security.CodeSigner;
import java.security.MessageDigest;
import java.security.cert.X509Certificate;
import java.util.HashSet;
import java.util.HexFormat;
import java.util.Locale;
import java.util.Set;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.zip.ZipEntry;
import java.util.zip.ZipFile;

/** Compare an externally signed AAB with the reviewed unsigned file. No access to private keys. */
public final class VerifyUpload {
    private static void require(boolean test, String message) {
        if (!test) throw new SecurityException(message);
    }

    private static boolean metadata(String name) {
        return name.toUpperCase(Locale.ROOT)
            .matches("META-INF/(MANIFEST[.]MF|[^/]+[.](SF|RSA|DSA|EC))");
    }

    private static byte[] digest(InputStream stream) throws Exception {
        try (stream) {
            MessageDigest sha = MessageDigest.getInstance("SHA-256");
            byte[] block = new byte[32768];
            for (int n; (n = stream.read(block)) != -1; ) sha.update(block,0,n);
            return sha.digest();
        }
    }

    static void verify(Path original, Path signed, String pin) throws Exception {
        byte[] certPin = HexFormat.of().parseHex(pin.replace(":", "").strip());
        require(certPin.length == 32, "Expected the public upload certificate SHA-256");
        Set<String> expected = new HashSet<>(), seen = new HashSet<>();
        try (ZipFile source = new ZipFile(original.toFile());
             JarFile target = new JarFile(signed.toFile(), true)) {
            var input = source.entries();
            while (input.hasMoreElements()) {
                ZipEntry e = input.nextElement();
                if (e.isDirectory()) continue;
                require(!metadata(e.getName()), "The reference must be an unsigned AAB");
                require(expected.add(e.getName()), "Duplicate reference path");
            }
            require(expected.containsAll(Set.of("BundleConfig.pb", "base/manifest/AndroidManifest.xml",
                    "base/dex/classes.dex", "base/resources.pb")), "Reference is not a zRelay bundle");
            var entries = target.entries();
            while (entries.hasMoreElements()) {
                JarEntry entry = entries.nextElement();
                String name = entry.getName();
                require(seen.add(name), "Duplicate path in signed archive");
                if (entry.isDirectory() || metadata(name)) continue;
                require(expected.remove(name), "Extra content in signed output");
                // Consume all bytes so that the JDK can check the per-entry signature.
                byte[] actual = digest(target.getInputStream(entry));
                require(MessageDigest.isEqual(actual, digest(source.getInputStream(source.getEntry(name)))),
                        "Bundle payload changed after review");
                CodeSigner[] signers = entry.getCodeSigners();
                require(signers != null && signers.length == 1, "Expected one verified signer per payload entry");
                var cert = (X509Certificate) signers[0].getSignerCertPath().getCertificates().get(0);
                cert.checkValidity();
                require(MessageDigest.isEqual(certPin, MessageDigest.getInstance("SHA-256").digest(cert.getEncoded())),
                        "Unexpected upload certificate");
            }
            require(expected.isEmpty(), "Missing content in signed output");
        }
    }

    public static void main(String[] args) throws Exception {
        if (args.length != 3) throw new IllegalArgumentException("unsigned.aab signed.aab UPLOAD_CERT_SHA256");
        verify(Path.of(args[0]), Path.of(args[1]), args[2]);
        System.out.println("Upload identity and reviewed bundle contents verified. No upload performed.");
    }
}
