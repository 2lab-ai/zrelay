# Build and release

For an Android App Bundle, follow the [Google Play build guide](PLAY-BUILD.md). For a standalone APK or the optional zRelay Connect desktop helper, use the instructions below. The Android app uses Java and an NDK library for bulk transfers. Connect uses Go and the [pinned network modules](../desktop/go.mod).

## Requirements

On Linux x86-64 use JDK 21, Android command-line tools, Go 1.23.1+, Python 3.9+, Bash, zip, OpenSSL 3, curl and GNU coreutils. Set `JAVA_HOME` and `ANDROID_HOME`. Put Go and the JDK tools on your path. CI selects Go 1.27.5. Use an SDK manager that understands platform 37.0.

```bash
"$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" 'platforms;android-37.0' 'build-tools;35.0.0' 'ndk;28.2.13676358'
bash scripts/build.sh
(cd out && sha256sum -c zRelay*.sha256)
```

The app runs on Android 11 and up (min SDK 30), targets SDK 36 and compiles with SDK 37.0. To share on devices without Wi-Fi Direct, select the temporary hotspot. This mode uses Android’s local-only hotspot API. Tests run before packaging. The APK includes the manifesto and privacy policy in English and Korean. The APK build runs `bash scripts/desktop.sh` automatically. Run that script on its own to build only Connect.

## Offline Connect downloads

The build downloads the pinned Go modules, checks their hashes against `desktop/go.sum` and verifies the module cache. It obtains [Wintun 0.14.1](https://www.wintun.net/) and checks the archive, both Windows DLLs and the license by SHA-256. To build without a network connection, populate the Go module cache first with `(cd desktop && go mod download)`, set `GOPROXY=off` and point `WINTUN_ZIP` to the unmodified official ZIP.

The desktop build consumes the native UI outputs of `.github/workflows/desktop-ui.yml` for this exact checkout. Place the contents of the three `desktop-ui-*` artifacts in `out/ui/`, or point `ZRELAY_UI_DIR` to that directory. To build those inputs locally, run `bash ui/macos/bundle.sh out/ui` on macOS with Xcode and the pinned Go compiler. Run `bash ui/linux/build.sh out/ui` on both x64 and ARM64 Linux hosts with GTK 3.24 development files, a C compiler and desktop-file-utils. Collect `macos-arm64.zip`, `macos-amd64.zip`, `linux-arm64` and `linux-amd64` together. The Windows GUI is cross-compiled with the engine. macOS uses local ad-hoc signing without notarization.

The desktop script checks Java-to-Go discovery, runs the Go tests and vets each target. It writes six ZIPs and their SHA-256 files to `out/`. Each ZIP contains a native executable, the project, Go and dependency licenses, and the English and Korean setup guides.

| OS | Filename suffixes | Executable |
|---|---|---|
| macOS | `macos-amd64`, `macos-arm64` | `zRelay.command` launches `zRelay-Connect` |
| Windows | `windows-amd64`, `windows-arm64` | `zRelay-Connect.exe` with its matching `wintun.dll` |
| Linux | `linux-amd64`, `linux-arm64` | `zRelay-Connect` |

The standalone APK stores these files under `assets/connect/`. The Play bundle stores them under `base/assets/connect/`. The Android app serves the packaged bytes to an [approved laptop](PROXY-SETUP.md) on the private Wi-Fi. It never downloads or runs the desktop programs. The user chooses a ZIP, checks its hash and runs the extracted program on the laptop.

To compare the packaged ZIPs and checksums with the local build, use the command matching your artifact.

```bash
python3 -B scripts/connect_assets.py verify out/unsigned.apk
python3 -B scripts/connect_assets.py verify-bundle out/zRelay-unsigned.aab
```

## Mac network helper

The first All apps connection on a Mac installs a copy of `zRelay-Connect` as a launchd service, and an update of the app keeps that copy. So a change to the privileged side reaches a Mac only with a higher `serviceVersion` in `desktop/service.go` and the same number in `ui/macos/main.swift`. Every Mac then asks for its administrator password once more. Raise it only for a change that needs it. `TestInstalledServiceUnderstandsThisApp` fails if the messages between the app and the helper change. CI installs, starts and removes the service on a disposable Mac.

## Kernel transfer tests

The APK build requires NDK r28c. Set ANDROID_NDK_HOME if it is outside the standard SDK directory. The library is linked for API 30 on arm64-v8a, armeabi-v7a, x86_64 and x86. The ARM64 build calls bionic splice from [assembly](../app/src/main/cpp/pump_arm64.S). The other builds use [C](../app/src/main/cpp/pump.c). Both the ELF load segments and uncompressed libraries in the APK use 16 KiB alignment.

On Linux, install a C compiler, gcc-aarch64-linux-gnu, libc6-dev-arm64-cross and qemu-user for the second command. It tests the actual ARM64 code on an emulated Linux processor. The host benchmark runs only on the current CPU.

```bash
bash scripts/test-native.sh --bench
ZRELAY_REQUIRE_ARM_TEST=true bash scripts/test-native.sh
```

The kernel path is enabled by default for eligible transfers. Compare both modes with real downloads. See [performance and limitations](PERFORMANCE.md#data-path).

## Automation

GitHub Actions builds on pushes, pull requests and manual runs. Download the unsigned APK and zRelay-Connect from a successful [run](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml). Artifacts expire after 14 days. Publishing a GitHub Release requires an explicit release request: push a version tag, or choose **Run workflow** on `main` and enter the version. The manual run accepts only the version in the Android manifest and the Mac app, and creates the tag when it publishes. The Linux job runs the Go race detector. Publication waits for the native Go tests on macOS and Windows, the pinned Android signing identity and checksum verification. The release job compares the six ZIPs and checksums inside the signed APK with the desktop artifacts, then checks the published digests.

## Homebrew distribution

After a stable release, generate the formula from the release metadata and compare it with the [tap](https://github.com/2lab-ai/homebrew-tap/blob/master/Formula/zrelay.rb). Verify the release checksums before publishing the formula.

```bash
curl -fsSL https://api.github.com/repos/2lab-ai/zrelay/releases/latest | python3 scripts/render-homebrew.py > zrelay.rb
```

Run [Verify public downloads](https://github.com/2lab-ai/zrelay/actions/workflows/inventory.yml) from the Actions tab after updating the tap. It checks anonymous access, compares the six desktop archives with the APK, and tests installation on macOS. The checksum files confirm that the downloads agree with the release. Verify the Android signer separately.

## Signing

The Android APK signing step checks the pinned RSA-3072 certificate fingerprint, expiration and key match. It then verifies the signed APK, the signer count and the certificate fingerprint. If the signing identity is missing or does not match, release signing stops.

**Expected signer certificate SHA-256**

```text
8ec76fbae4b32a225576bc39a8fa4e5c279e443dbf967d9d5dab8fa21185e6aa
```

```bash
"$ANDROID_HOME/build-tools/35.0.0/apksigner" verify --verbose --print-certs zRelay.apk
```

The repository secret `ZRELAY_ANDROID_SIGNING_IDENTITY` contains Base64 PKCS#8 DER and Base64 X.509 DER separated by one period. Only the signing step receives this input. Decoded files are temporary, and only the certificate fingerprint is pinned in source. Protect workflows, signing scripts, tags and write access. Keep private signing material in approved secret storage. The public certificate fingerprint cannot recover a lost key.

Pull requests build an unsigned APK without access to the signing step. Local builds without an identity use a disposable signature and produce `zRelay-test.apk`. Local developers can provide a keystore through `ZRELAY_KEYSTORE_B64`, `ZRELAY_STORE_PASSWORD`, `ZRELAY_KEY_ALIAS` and optionally `ZRELAY_KEY_PASSWORD`. Desktop builds lack Apple notarization and a Windows publisher signature.

Obtain the checksum for the exact ZIP from a trusted release. A checksum downloaded with the file over local HTTP only detects unintentional damage. Compare the output of the appropriate command with the trusted value. Substitute your own ZIP filename.

| System | Command |
|---|---|
| macOS | `shasum -a 256 zRelay-Connect-macos-arm64.zip` |
| Windows PowerShell | `Get-FileHash -Algorithm SHA256 zRelay-Connect-windows-amd64.zip` |
| Linux | `sha256sum zRelay-Connect-linux-amd64.zip` |

## HTTPS regression test

Run `bash scripts/test-https.sh` on Linux with JDK 21, OpenSSL 3 and curl. This local test also runs during assembly. It verifies certificate trust with a disposable fixture CA, verifies all 131,073 response bytes, simulates a failed upstream dial and an early TLS reset, and checks recovery and the per-IP counters. All sockets are loopback. No test CA is installed.

## Android duplex regression

An idle upload on Android can block replies sent through the output stream of a channel-backed socket. Run the same [GuestScopeTest](../tests/GuestScopeTest.java) used in assembly on an Android 36 test emulator. Its loopback test checks 131,072 reply bytes, TCP half-close, accounting and a separate UDP reply. Set `ANDROID_SERIAL` to the test emulator and put the SDK build tools and platform tools on `PATH`.

```bash
set -eu
work=$(mktemp -d)
mkdir "$work/classes"
javac --release 8 -encoding UTF-8 -sourcepath app/src/main/java -d "$work/classes" tests/GuestScopeTest.java
jar --create --file "$work/input.jar" -C "$work/classes" .
d8 --release --min-api 30 --force-enable-assertions --lib "$ANDROID_HOME/platforms/android-36/android.jar" --output "$work/test.jar" "$work/input.jar"
chmod 0444 "$work/test.jar"
remote="/data/local/tmp/zr-duplex-$(basename "$work").jar"
adb -s "${ANDROID_SERIAL:?}" shell "test ! -e $remote"
adb -s "$ANDROID_SERIAL" push "$work/test.jar" "$remote"
adb -s "$ANDROID_SERIAL" shell "CLASSPATH=$remote app_process /system/bin ai.twolab.relay.GuestScopeTest --duplex"
```

Expect both `WEB CONNECT PASS` and `ZUDP PASS`. The test uses the production listener and quota wrapper. It leaves a read-only test JAR on the emulator and does not install an APK or change network settings.

## Multiple clients

On Linux the assembly runs [MultiDeviceTest](../tests/MultiDeviceTest.java) with three independent loopback source IPs. It maps those addresses to a test subnet only at the approval boundary. Three real tunnels exchange distinct payloads. Blocking the middle IP closes its sockets while the other two continue. A fresh session requires approval again. This checks proxy isolation independently of the radio.
