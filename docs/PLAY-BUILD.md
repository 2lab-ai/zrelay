# zRelay · Google Play bundle

The Play build produces an **unsigned Android App Bundle** for `ai.twolab.relay` with min SDK 30 and target SDK 36. The app version and version code come from the [manifest](../app/src/main/AndroidManifest.xml). Confirm the package name and version code in Play Console before signing. Keep the matching checks in `scripts/play_bundle.py` in sync with the manifest.

## GitHub Actions

[Verify unsigned Android App Bundle](../.github/workflows/play-aab.yml) runs on pushes to `play/verify-aab-*` branches when the repository is private. On a public repository the job is skipped. Use the local steps below to build and verify the bundle. It checks the relay on Linux and emulated ARM64 before compiling all four Android ABIs. With unfinished contact fields, automatic builds produce an explicitly labeled QA bundle.

To prepare an upload, set the same confirmed publisher and public contact in both policy files and run the strict build below. Download the unsigned bundle and checksum together, then compare the policy artifact with the public page. These artifacts expire after seven days. The workflow has read-only repository access, no signing identity and no Play publishing step.

## Local inputs

Use a Linux x86-64 host with JDK 21, Go 1.23.1+, Python 3.9+, Bash and GNU core utilities. Put `javac`, `go` and `sha256sum` on your path. CI selects Go 1.27.5. The desktop build needs the pinned Go modules in the module cache or access to the Go module proxy for the initial verified download. The host regression tests also use a C compiler. Use the project SDK platform `android-37.0`, Build Tools `35.0.0` for D8 and lambda stubs, and NDK r28c `28.2.13676358`. Point `AAPT2` to a trusted, executable Google Maven AAPT2 supporting protobuf output. Use the standalone bundletool-all 1.18.3 JAR with support for `PAGE_ALIGNMENT_16K`. Record tool versions and file checksums on the approved host.

Confirm the publisher and contact fields in both `app/src/main/assets/privacy-en.txt` and `privacy-ko.txt`. Verify that the public policy and support details match the release. These are zRelay release checks. They cannot verify ownership of an address, a published policy, or the developer account.

```bash
# From the project root, with existing local binaries.
export ANDROID_HOME=/absolute/path/to/android-sdk
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/28.2.13676358"
export AAPT2=/absolute/path/to/google-maven-aapt2
export BUNDLETOOL_JAR=/absolute/path/to/bundletool-all.jar
bash scripts/play-host.sh
bash scripts/play-bundle.sh preflight
bash scripts/play-bundle.sh build
bash scripts/play-bundle.sh verify out/zRelay-unsigned.aab
(cd out && sha256sum -c zRelay-unsigned.aab.sha256)
```

The script has no network, SDK installation, signing, credential generation, or publication steps. A nonzero preflight or build status means that run did not produce a verified candidate. Any earlier outputs left in `out/` must be treated as stale.

## What the build validates

1. The source manifest and localized policy markers are checked before compilation. The script calls AAPT2 with protobuf output, compiles application Java, builds release DEX with D8, and invokes the existing native build for four ABIs.
2. The build runs `scripts/desktop.sh` and packages the [six offline Connect ZIPs](BUILD.md#offline-connect-downloads) with their SHA-256 files under `base/assets/connect/`. The phone serves the packaged files locally to approved laptops. The desktop executables run only on the laptop. The base module also contains the protobuf manifest, resources, bilingual policy and manifesto, DEX and JNI libraries. The bundle requests uncompressed native libraries at 16 KiB alignment.
3. The script invokes `bundletool build-bundle`, `validate`, `dump manifest` and `dump config`. Before publishing to the local output directory it checks release flags, permissions, the connected-device foreground service, package metadata, ZIP integrity, native inventory and ELF load segments. A valid ZIP on its own cannot establish that an Android bundle is usable.
4. `verify` can be run separately against a bundle with just Java, Python, core utilities and bundletool available. It checks the embedded Connect files and other bundle contents without running Go. It does not authenticate a signature or establish that an installed split APK respects the requested alignment.

## Separate approvals before distribution

- Run the host test suites and execute device tests. Test the actual delivered Android 16+ UI, permission denials, screen-off behavior, private Wi-Fi and approval flow, recovery and explicit stop. Include a 16 KiB device. Check each APK with native libraries using `zipalign -c -P 16 -v 4 FILE.apk` on the approved host.
- Confirm the **app signing certificate** in Play Console separately from the **upload certificate**. Play signs the APKs it delivers. The upload certificate identifies the submitter. The pinned standalone APK certificate SHA-256 is `8ec76fbae4b32a225576bc39a8fa4e5c279e443dbf967d9d5dab8fa21185e6aa`. Keep all private signing material in the approved signing environment.
- Once separately authorized, sign the AAB with an approved upload identity and a JAR signing tool, then verify its signature, upload certificate and final checksum. Android APK signing tools do not sign AAB files. Test generated split APKs with explicit authorized signing. A bare `bundletool build-apks` invocation can fall back to a debug key and is deliberately omitted.
- Play Console review, user declarations, policy URLs, release tracks and publication are separate operations.

## Android references

- [Command-line AAB packaging and AAPT2](https://developer.android.com/build/building-cmdline#bundletool-build)
- [bundletool and APK generation](https://developer.android.com/tools/bundletool)
- [16 KiB page sizes and alignment verification](https://developer.android.com/guide/practices/page-sizes)
- [Bundle configuration schema](https://github.com/google/bundletool/blob/master/src/main/proto/config.proto)
- [App signing and upload certificates](https://developer.android.com/studio/publish/app-signing)

## Keep the public privacy page and the app synchronized

Use the two text files under `app/src/main/assets` as the policy source. Confirm the operator, public privacy contact, retention and actual traffic paths. After editing either text, refresh the repository policy with `python3 scripts/play-public-policy.py` and run `python3 scripts/play-policy.py ../zRelay-Privacy.html`. This renders an English and Korean static page locally with no login, external assets, analytics or publishing step. Review the page before separately authorizing hosting. `--draft` marks a local proof and allows missing fields. Do not use a draft as the public policy.

## Run internal packaging checks while contact details are pending

The release commands above keep their strict checks. To test the compiler and packager before both policy texts are final, use the same environment and run the following commands from the Android root.

```bash
bash scripts/play-bundle.sh candidate
bash scripts/play-bundle.sh verify-candidate out/zRelay-QA-unsigned.aab
```

The candidate uses a temporary manifest with the visible label **zRelay QA** and a QA version suffix. Its application ID and version code are kept identical for packaging tests. The candidate may include a draft privacy policy. Never distribute it. The release verifier rejects a QA manifest and the QA verifier rejects a release manifest. The source manifest stays unchanged.

## Check unsigned splits and the signed output

Both build modes require **bundletool-all 1.18.3**. After bundle validation, the Java API creates an unsigned, temporary APK set without consulting the default debug keystore. The build rejects any APK signing block or JAR signature in that set. It checks the Connect assets, DEX presence, all four ABIs, matching JNI payloads, ELF alignment, ZIP offsets and Build Tools zipalign. Temporary APKs are discarded. Use a separate device test for actual Play-generated APKs.

After signing separately in the approved signing environment, run the following verification with the public SHA-256 fingerprint of the **upload** certificate from an independent source. The tool has no access to the private key. It checks JAR signatures, the pin, and equality of the unpacked unsigned and signed payloads. Verify the delivery certificate separately in Play Console.

```bash
bash scripts/play-bundle.sh verify out/zRelay-signed.aab
java scripts/VerifyUpload.java out/zRelay-unsigned.aab out/zRelay-signed.aab "$UPLOAD_CERT_SHA256"
```

[BuildApksCommand API](https://github.com/google/bundletool/blob/1.18.3/src/main/java/com/android/tools/build/bundletool/commands/BuildApksCommand.java) · [Bundletool signing behavior](https://github.com/google/bundletool/blob/1.18.3/src/main/java/com/android/tools/build/bundletool/io/ApkSigner.java)
