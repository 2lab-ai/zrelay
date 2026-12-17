# Build and release

The Android application uses Java and the Android SDK. The desktop helper uses Go’s standard library. No external application libraries are needed.

## Requirements

On Linux x86-64 use JDK 21, Android command-line tools, Go 1.22 or newer, Bash, zip, OpenSSL and GNU coreutils. Set JAVA_HOME and ANDROID_HOME. Use a recent SDK manager that understands platform 37.0.

```bash
"$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" 'platforms;android-37.0' 'build-tools;35.0.0'
bash scripts/build.sh
bash scripts/desktop.sh
(cd out && sha256sum -c zRelay*.sha256)
```

The APK targets Android 11 and up. Compile with SDK 37.0. Wi-Fi Direct is optional on the device. The temporary hotspot uses Android’s local-only hotspot API. The target SDK remains 35. Tests run before packaging. The APK contains both manifesto files as local assets. The desktop script verifies Java-to-Go discovery, tests and vets the helper and zips three native builds with the license and setup guide.

## Automation

GitHub Actions builds on pushes, pull requests and manual runs. Download zRelay-APK and zRelay-Connect from a successful [run](https://github.com/2lab-ai/zrelay/actions/workflows/apk.yml). Artifacts expire after 14 days. A version tag like v0.2.1 publishes a release. A main-branch commit whose entire subject is `Preview v0.2.0-preview.1` (or a new number matching that pattern) creates a prerelease at that exact commit. The Linux job also runs the Go race detector. The release waits for native Go tests on macOS and Windows. The Windows shortcut test uses a temporary folder. The release job validates checksums. A temporary APK signature always marks the release as a preview.

## Signing

A build without configured signing secrets creates a new temporary key, signs zRelay-test.apk, verifies it and removes the key. A different signature requires uninstalling the previous APK. That clears the saved Wi-Fi settings and phone identity. Use `-forget` in the helper before pairing again. The desktop previews have no Apple notarization or Windows publisher certificate.

For continuous updates use a private, backed-up key outside the repository. Configure Actions secrets ZRELAY_KEYSTORE_B64 (single-line Base64), ZRELAY_STORE_PASSWORD, ZRELAY_KEY_ALIAS, and ZRELAY_KEY_PASSWORD if different. Only main or a version tag gets these inputs at the signing step. Review changes to workflows and signing scripts and restrict write access to trusted maintainers. A fixed key produces zRelay.apk.

Checksums verify download integrity against a trusted release. To verify a single archive on macOS, use `shasum -a 256 -c <archive>.sha256`. On Windows compare `Get-FileHash <archive> -Algorithm SHA256` with the published checksum.
