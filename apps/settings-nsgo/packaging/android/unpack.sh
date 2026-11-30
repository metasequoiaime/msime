#!/bin/bash
# Take apart the AAR packaging/android/build.sh made, for the msime Android app's Gradle build (its unpackNsgo task runs this before every build that carries the NSGo settings):
#
#   packaging/android/unpack.sh <msime-settings-nsgo.aar>
#
#   jni/arm64-v8a/libnsgo.so -> target/android/jniLibs/arm64-v8a/libnsgo.so  (the Go app's executable; verify-native.sh checks it)
#   classes.jar              -> target/android/nsgo/classes.jar              (dev.oneo.nsgo, NsgoView and FileProvider)
#   assets/**                -> platforms/android/assets/nsgo/                (the app's resources, at the root of the APK's assets)
#
# The AAR is not a Gradle dependency (design section 5, risks 2 and 3): NSGo writes one per ABI with the same classes.jar, and its manifest forces extractNativeLibs. Taking it apart drops that manifest, whose one provider platforms/android/AndroidManifest.xml carries instead, so the manifest is held to the text this script was written against: when NSGo changes it, the merge has to be redone by hand and this fails until it is. classes.jar may hold dev.oneo.nsgo classes only and the app may declare none of its own, so no class comes twice.
set -euo pipefail

[ "$#" -eq 1 ] || { echo "usage: $0 <msime-settings-nsgo.aar>" >&2; exit 2; }
aar=$1
[ -f "$aar" ] || { echo "$aar is not a file" >&2; exit 1; }
repo=$(cd "$(dirname "$0")/../../../.." && pwd)
jni="$repo/target/android/jniLibs/arm64-v8a"
classes="$repo/target/android/nsgo"
assets="$repo/platforms/android/assets/nsgo"
manifest="$repo/platforms/android/AndroidManifest.xml"

# cmd/nsgo/embed.go aarManifest at the pinned NSGo version.
expected_manifest='<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="dev.oneo.nsgo">
    <uses-sdk android:minSdkVersion="28" />
    <uses-permission android:name="android.permission.INTERNET" />
    <uses-permission android:name="android.permission.ACCESS_NETWORK_STATE" />
    <application android:extractNativeLibs="true">
        <provider
            android:name="dev.oneo.nsgo.FileProvider"
            android:authorities="${applicationId}.nsgo.files"
            android:exported="false"
            android:grantUriPermissions="true" />
    </application>
</manifest>'

entries=$(unzip -Z1 "$aar")
while IFS= read -r entry; do
  case "$entry" in
    *..*|/*) echo "$aar: entry outside the archive: $entry" >&2; exit 1 ;;
    AndroidManifest.xml|classes.jar|R.txt|jni/arm64-v8a/libnsgo.so|assets/*|*/) ;;
    *) echo "$aar: unexpected entry $entry (an AAR for another ABI, or a newer NSGo layout)" >&2; exit 1 ;;
  esac
done <<< "$entries"
for required in AndroidManifest.xml classes.jar jni/arm64-v8a/libnsgo.so; do
  grep -qxF "$required" <<< "$entries" || { echo "$aar has no $required" >&2; exit 1; }
done

if [ "$(unzip -p "$aar" AndroidManifest.xml)" != "$expected_manifest" ]; then
  echo "$aar: the NSGo library manifest changed; merge it into platforms/android/AndroidManifest.xml by hand and update expected_manifest in $0" >&2
  exit 1
fi
grep -q 'android:name="dev.oneo.nsgo.FileProvider"' "$manifest" && grep -qF 'android:authorities="${applicationId}.nsgo.files"' "$manifest" \
  || { echo "platforms/android/AndroidManifest.xml must declare dev.oneo.nsgo.FileProvider with authorities \${applicationId}.nsgo.files" >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unzip -q "$aar" -d "$tmp"
foreign=$(unzip -Z1 "$tmp/classes.jar" | grep -vE '^(dev/|dev/oneo/|dev/oneo/nsgo/|dev/oneo/nsgo/[A-Za-z0-9_$]+\.class|META-INF/|META-INF/MANIFEST\.MF)$' || true)
[ -z "$foreign" ] || { printf '%s: classes.jar holds classes outside dev.oneo.nsgo:\n%s\n' "$aar" "$foreign" >&2; exit 1; }
if grep -rlq --include='*.java' '^package dev\.oneo\.nsgo' "$repo/platforms/android/java"; then
  echo "platforms/android/java declares classes in dev.oneo.nsgo, which classes.jar already defines" >&2
  exit 1
fi

mkdir -p "$jni" "$classes" "$assets"
install -m 755 "$tmp/jni/arm64-v8a/libnsgo.so" "$jni/libnsgo.so"
install -m 644 "$tmp/classes.jar" "$classes/classes.jar"
# Everything but the directory's own .gitignore is the previous AAR's.
find "$assets" -mindepth 1 -maxdepth 1 ! -name .gitignore -exec rm -rf {} +
if [ -d "$tmp/assets" ]; then
  cp -R "$tmp/assets/." "$assets/"
fi
echo "unpacked $aar: $jni/libnsgo.so, $classes/classes.jar, $(find "$assets" -type f ! -name .gitignore | wc -l | tr -d ' ') assets"
