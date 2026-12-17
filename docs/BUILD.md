# Build and release

The Android application uses Java and the Android SDK with an NDK library for bulk transfers. The desktop helper uses Go’s standard library. No external application libraries are needed.

## Requirements

On Linux x86-64 use JDK 21, Android command-line tools, Go 1.22 or newer, Bash, zip, OpenSSL, curl and GNU coreutils. Set JAVA_HOME and ANDROID_HOME. Use a recent SDK manager that understands platform 37.0.

```bash
"$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" 'platforms;android-37.0' 'build-tools;35.0.0' 'ndk;28.2.13676358'
bash scripts/build.sh
bash scripts/desktop.sh
(cd out && sha256sum -c zRelay*.sha256)
```

The APK targets Android 11 and up. Compile with SDK 37.0. Wi-Fi Direct is optional on the device. The temporary hotspot uses Android’s local-only hotspot API. The target SDK remains 35. Tests run before packaging. The APK contains both manifesto files as local assets. The desktop script verifies Java-to-Go discovery, tests and vets the helper and zips three native builds with the license and setup guide.

## Kernel transfer tests

The APK build requires NDK r28c. Set ANDROID_NDK_HOME if it is outside the standard SDK directory. The library is linked for API 30 on arm64-v8a, armeabi-v7a, x86_64 and x86. The ARM64 build calls bionic splice from [assembly](../app/src/main/cpp/pump_arm64.S). The other builds use [C](../app/src/main/cpp/pump.c). Both the ELF load segments and uncompressed libraries in the APK use 16 KiB alignment.

On Linux, install a C compiler, gcc-aarch64-linux-gnu, libc6-dev-arm64-cross and qemu-user for the second command. It tests the actual ARM64 code on an emulated Linux processor. The host benchmark runs only on the current CPU.

```bash
bash scripts/test-native.sh --bench
ZRELAY_REQUIRE_ARM_TEST=true bash scripts/test-native.sh
```

The kernel path is enabled by default for eligible transfers. Compare both modes on a phone from **Settings → Proxy → Compare on this phone**. This loopback check requires no laptop. See [performance and limitations](PERFORMANCE.md#preview-7).

## Automation

GitHub Actions builds on pushes, pull requests and manual runs. Download zRelay-APK and zRelay-Connect from a successful [run](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml). Artifacts expire after 14 days. A version tag like v0.2.1 publishes a release. A main-branch commit whose entire subject is `Preview v0.2.0-preview.1` (or a new number matching that pattern) creates a prerelease at that exact commit. The Linux job also runs the Go race detector. The release waits for native Go tests on macOS and Windows. The Windows shortcut test uses a temporary folder. The release job validates checksums. Releases require the pinned signing identity. After publishing, the job compares all eight asset digests against the uploaded files.

## Signing

Starting with **0.2.0-preview.4**, zRelay uses one RSA-3072 signing identity for private builds from main and version tags. The signing step checks the certificate fingerprint, expiration and key match before signing. It then verifies the APK, one signer and the certificate fingerprint again. If the identity disappears or changes, release signing stops.

**Expected signer certificate SHA-256**

```text
8ec76fbae4b32a225576bc39a8fa4e5c279e443dbf967d9d5dab8fa21185e6aa
```

```bash
"$ANDROID_HOME/build-tools/35.0.0/apksigner" verify --verbose --print-certs zRelay.apk
```

The repository secret `ZRELAY_ANDROID_SIGNING_IDENTITY` contains Base64 PKCS#8 DER and Base64 X.509 DER separated by one period. Only the signing step receives this input. Decoded files are temporary, and only the certificate fingerprint is pinned in source. Protect workflows, signing scripts, tags and write access. This deployment stores the private key only as a repository secret. The public fingerprint cannot recover it. Do not delete or replace the secret. Losing the key prevents updates under the same identity.

PR and local builds default to a new disposable signature with the name `zRelay-test.apk`. Local developers can supply their own keystore with `ZRELAY_KEYSTORE_B64`, `ZRELAY_STORE_PASSWORD`, `ZRELAY_KEY_ALIAS` and optionally `ZRELAY_KEY_PASSWORD`. Those signatures are independent of the official build. Preview 1 through 3 used disposable keys. [Migration steps](CONNECT.md#upgrading-a-preview) cover the one-time reinstall and pairing reset. The desktop previews lack Apple notarization and a Windows publisher certificate.

Checksums verify download integrity against a trusted release. To verify a single archive on macOS, use `shasum -a 256 -c <archive>.sha256`. On Windows compare `Get-FileHash <archive> -Algorithm SHA256` with the published checksum.

## HTTPS regression test

Run `bash scripts/test-https.sh` on Linux with JDK 21, OpenSSL 3 and curl. This local test also runs during assembly. It verifies certificate trust with a disposable fixture CA, verifies all 131,073 response bytes, simulates a failed upstream dial and an early TLS reset, and checks recovery and the per-IP counters. All sockets are loopback. No test CA is installed.

## Multiple clients

On Linux the assembly runs [MultiDeviceTest](../tests/MultiDeviceTest.java) with three independent loopback source IPs. It maps those addresses to a test subnet only at the approval boundary. Three real tunnels exchange distinct payloads. Blocking the middle IP closes its sockets while the other two continue. A fresh session requires approval again. This checks proxy isolation independently of the radio.
