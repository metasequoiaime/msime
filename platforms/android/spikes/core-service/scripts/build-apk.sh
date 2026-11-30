#!/usr/bin/env bash
# Assembles the spike's debug APK with the product's Gradle wrapper (platforms/android/gradle-app/gradlew, same Gradle and AGP versions), pointed at this standalone project. Run scripts/build-native.sh first. Output: build/outputs/apk/debug/msime-core-service-spike-debug.apk. Runs without a Gradle daemon so nothing stays behind.
set -euo pipefail
spike=$(cd "$(dirname "$0")/.." && pwd)
[[ -f "$spike/build/native/jniLibs/arm64-v8a/libmsime_core.so" ]] || { echo "run scripts/build-native.sh first" >&2; exit 1; }
export ANDROID_HOME=${ANDROID_HOME:-$HOME/Library/Android/sdk}
"$spike/../../gradle-app/gradlew" -p "$spike" --no-daemon assembleDebug
ls -l "$spike/build/outputs/apk/debug/"*.apk
