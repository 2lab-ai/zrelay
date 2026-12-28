#!/usr/bin/env bash
# Draws the screens of the phone app on this computer, without a phone or an emulator.
# The pictures are in out/screens/shots. Text that is cut off or too small is listed.
# Needs JDK 21, Gradle and the Android SDK (platform 36, build tools 35.0.0) in ANDROID_HOME.
# The first run downloads Robolectric.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
: "${ANDROID_HOME:?}" "${JAVA_HOME:?}"; export PATH="$JAVA_HOME/bin:$PATH"
here=$PWD; work=$here/out/screens; tools=$ANDROID_HOME/build-tools/35.0.0; android=$ANDROID_HOME/platforms/android-36/android.jar
mkdir -p "$work"/{libs,shots}; b=$(mktemp -d "$work/build.XXXXXX")
mkdir -p "$b"/{gen,app,test/ai/twolab/relay,classes,config/com/android/tools}
if [[ -z $(ls "$work/libs") ]]; then
  gradle -q -p bench/screens --project-cache-dir "$work/gradle" -Pto="$work/libs" libs
  for aar in "$work"/libs/*.aar; do unzip -p "$aar" classes.jar > "${aar%.aar}-aar.jar"; done
fi
"$tools/aapt2" compile --dir app/src/main/res -o "$b/res.zip"
"$tools/aapt2" link -I "$android" --manifest app/src/main/AndroidManifest.xml --java "$b/gen" -o "$b/res.apk" "$b/res.zip" --auto-add-overlay -A app/src/main/assets
find app/src/main/java "$b/gen" -name '*.java' > "$b/sources"
javac -encoding UTF-8 -source 8 -target 8 -Xlint:-options -nowarn -bootclasspath "$android:$tools/core-lambda-stubs.jar" -d "$b/app" "@$b/sources" 2>&1 | { grep -v '^Note' || true; }
cat > "$b/config/com/android/tools/test_config.properties" <<P
android_merged_manifest=$here/app/src/main/AndroidManifest.xml
android_merged_assets=$here/app/src/main/assets
android_resource_apk=$b/res.apk
android_custom_package=ai.twolab.relay
P
for f in Shots Lab; do cp "bench/screens/$f.java.txt" "$b/test/ai/twolab/relay/$f.java"; done
libs=$(printf '%s:' "$work"/libs/*.jar)
javac -nowarn -d "$b/classes" -cp "$b/app:$libs:$android" "$b"/test/ai/twolab/relay/*.java 2>&1 | { grep -A3 error || true; }
java -Xmx3g -Dout="$work/shots" -Drobolectric.logging.enabled=false --add-opens java.base/java.lang=ALL-UNNAMED --add-opens java.base/java.util=ALL-UNNAMED \
  -cp "$b/config:$b/classes:$b/app:$libs:$android" org.junit.runner.JUnitCore ai.twolab.relay.Shots 2>&1 | { grep -v '^	at org\.\|^	at java\|^	at jdk\|WARNING' || true; }
