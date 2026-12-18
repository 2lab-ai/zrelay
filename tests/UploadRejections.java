import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;

/** Rejection cases only. Uses no certificate, key, signature generation or signing tool. */
public final class UploadRejections {
    private static void reject(Path reference, Path input, String pin, String reason) throws Exception {
        try { VerifyUpload.verify(reference, input, pin); }
        catch (SecurityException ex) {
            if (ex.getMessage().contains(reason)) return;
            throw ex;
        }
        throw new AssertionError("Accepted " + reason);
    }

    private static void sample(Path target, String version) throws Exception {
        try (var out = new ZipOutputStream(Files.newOutputStream(target))) {
            for (String path : List.of("BundleConfig.pb", "base/manifest/AndroidManifest.xml",
                    "base/dex/classes.dex", "base/resources.pb")) {
                out.putNextEntry(new ZipEntry(path));
                out.write(version.getBytes(java.nio.charset.StandardCharsets.UTF_8));
                out.closeEntry();
            }
        }
    }

    public static void main(String[] args) throws Exception {
        Path ref=Path.of(args[0],"input.zip"), other=Path.of(args[0],"changed.zip");
        String pin="00".repeat(32);
        sample(ref,"test"); sample(other,"different");
        reject(ref,ref,"00","public upload certificate");
        reject(ref,ref,pin,"one verified signer");
        reject(ref,other,pin,"payload changed");
        System.out.println("Upload verification PASS: malformed pin, unsigned payload and changed payload all rejected. No positive signature test.");
    }
}
