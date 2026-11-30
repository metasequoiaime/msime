#!/usr/bin/env bash
# Builds the spike's three arm64-v8a libraries into build/native/jniLibs/arm64-v8a on this Mac: libmsime_core.so (Go c-shared, engine-go's msime_engine_static variant as in WP0-E), libspike_ime.so (the C JNI shim of the keystroke path) and a copy of libmsime_engine.so. No cargo here: the engine comes from scripts/build-engine.sh on the build machine.
#
#   build-native.sh <dir holding libmsime_engine.so>
set -euo pipefail
engine_dir=$(cd "$1" && pwd)
spike=$(cd "$(dirname "$0")/.." && pwd)
repo_root=$(cd "$spike/../../../.." && pwd)
android_sdk=${ANDROID_HOME:-$HOME/Library/Android/sdk}
toolchain=$android_sdk/ndk/28.2.13676358/toolchains/llvm/prebuilt/darwin-x86_64
cc=$toolchain/bin/aarch64-linux-android28-clang
out=$spike/build/native/jniLibs/arm64-v8a
mkdir -p "$out" "$spike/build/native/include"
cp "$engine_dir/libmsime_engine.so" "$out/libmsime_engine.so"
(
  cd "$spike/go"
  GOTOOLCHAIN=go1.27.4 GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="$cc" \
    CGO_LDFLAGS="-L$out -Wl,-z,max-page-size=16384" \
    go build -trimpath -buildmode=c-shared -tags msime_engine_static \
    -ldflags=-extldflags=-Wl,-soname,libmsime_core.so \
    -o "$out/libmsime_core.so" .
)
# go build writes the cgo header next to the library; it is not part of the APK.
mv "$out/libmsime_core.h" "$spike/build/native/include/"
"$cc" -std=c11 -O2 -shared -fPIC -Wall -Wextra -Werror -Wl,--no-undefined -Wl,-z,max-page-size=16384 -Wl,-soname,libspike_ime.so \
  -I"$repo_root/crates/engine-capi/include" "$spike/native/ime_jni.c" -L"$out" -lmsime_engine -o "$out/libspike_ime.so"
for library in "$out"/*.so; do
  printf '%s %s bytes\n' "$(basename "$library")" "$(wc -c < "$library" | tr -d " ")"
  "$toolchain/bin/llvm-readelf" -lW "$library" | grep LOAD
  "$toolchain/bin/llvm-readelf" -dW "$library" | grep -E 'NEEDED|SONAME'
done
