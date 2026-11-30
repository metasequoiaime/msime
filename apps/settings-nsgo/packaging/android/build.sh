#!/bin/bash
# Build the NSGo settings for the Android app: `go tool nsgo build -embed -target android_arm64` writes out/msime-settings-nsgo-<version>-android_arm64/msime-settings-nsgo.aar, which the Android Gradle build unpacks (packaging/android/unpack.sh, its unpackNsgo task). Gradle builds the NSGo settings into an arm64-v8a APK when this AAR is there, or fails without it when -PmsimeNsgo=true asks for them; without it, or with -PmsimeNsgo=false, the APK is built without them.
#
#   packaging/android/build.sh
#
# Only arm64-v8a: Go links android/arm64 without cgo (cmd/nsgo/android.go), so this needs Go 1.26 and no NDK, and the Mac building it need not be the one running Gradle (rbuild mirrors out/ to the Studio). android_x64 would need the NDK's clang and a second AAR whose classes.jar duplicates this one's; the x86_64 APK simply goes without the NSGo settings. Older AARs in out/ are removed first, as Gradle takes exactly one.
set -euo pipefail

app=$(cd "$(dirname "$0")/../.." && pwd)
cd "$app"
rm -rf out/msime-settings-nsgo-*-android_arm64
GOTOOLCHAIN=${GOTOOLCHAIN:-go1.27.4} CGO_ENABLED=0 go tool nsgo build -embed -target android_arm64
aar=$(ls out/msime-settings-nsgo-*-android_arm64/msime-settings-nsgo.aar)
echo "$app/$aar"
