import com.android.tools.build.bundletool.androidtools.Aapt2Command;
import com.android.tools.build.bundletool.commands.BuildApksCommand;
import com.android.tools.build.bundletool.model.version.BundleToolVersion;
import java.nio.file.Files;
import java.nio.file.Path;

/** Build a disposable APK set for packaging tests without loading a debug keystore. */
public final class UnsignedApks {
    public static void main(String[] args) throws Exception {
        if (args.length != 3) throw new IllegalArgumentException("Expected app.aab output.apks aapt2");
        if (!"1.18.3".equals(BundleToolVersion.getCurrentVersion().toString())) {
            throw new IllegalStateException("Use the reviewed bundletool-all 1.18.3");
        }
        Path bundle = Path.of(args[0]).toRealPath();
        Path output = Path.of(args[1]).toAbsolutePath();
        Path aapt2 = Path.of(args[2]).toRealPath();
        if (Files.exists(output) || !Files.isRegularFile(bundle) || !Files.isExecutable(aapt2)) {
            throw new IllegalArgumentException("Expected an AAB, a new output path and an executable AAPT2");
        }
        // The CLI's fromFlags() may load an existing debug keystore. Do not use it here.
        BuildApksCommand command = BuildApksCommand.builder()
            .setBundlePath(bundle)
            .setOutputFile(output)
            .setAapt2Command(Aapt2Command.createFromExecutablePath(aapt2))
            .build();
        if (command.getSigningConfiguration().isPresent()
                || command.getSigningConfigurationProvider().isPresent()
                || command.getSourceStamp().isPresent()
                || command.getGenerateOnlyForConnectedDevice()) {
            throw new IllegalStateException("No signing, source stamp or connected device is permitted");
        }
        command.execute();
        System.out.println("Unsigned APK set built for temporary, offline inspection only.");
    }
}
