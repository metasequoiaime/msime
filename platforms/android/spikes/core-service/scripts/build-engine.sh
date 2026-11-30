#!/usr/bin/env bash
# Builds libmsime_engine.so (msime-engine-capi, release) for arm64-v8a with the link flags of platforms/android/build-native.sh. Cargo runs on the build machine: from the repository root, `rbuild bash platforms/android/spikes/core-service/scripts/build-engine.sh`, then pull back target/wp0f/out.
set -euo pipefail
repo_root=$(cd "$(dirname "$0")/../../../../.." && pwd)
cd "$repo_root"
android_sdk=${ANDROID_HOME:-$HOME/Library/Android/sdk}
toolchain=$android_sdk/ndk/28.2.13676358/toolchains/llvm/prebuilt/darwin-x86_64
export CARGO_TARGET_DIR=$repo_root/target/wp0f
out=$CARGO_TARGET_DIR/out/arm64-v8a
env CC_aarch64_linux_android="$toolchain/bin/aarch64-linux-android28-clang" \
  AR_aarch64_linux_android="$toolchain/bin/llvm-ar" \
  CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER="$toolchain/bin/aarch64-linux-android28-clang" \
  CARGO_TARGET_AARCH64_LINUX_ANDROID_RUSTFLAGS="-C link-arg=-Wl,-z,max-page-size=16384 -C link-arg=-Wl,--build-id=sha1 -C link-arg=-Wl,--pack-dyn-relocs=relr -C link-arg=-Wl,--use-android-relr-tags -C link-arg=-Wl,-soname,libmsime_engine.so" \
  cargo build -p msime-engine-capi --release --lib --locked --target aarch64-linux-android
mkdir -p "$out"
cp "$CARGO_TARGET_DIR/aarch64-linux-android/release/libmsime_engine_capi.so" "$out/libmsime_engine.so"
"$toolchain/bin/llvm-readelf" -dW "$out/libmsime_engine.so" | grep -E 'NEEDED|SONAME'
ls -l "$out/libmsime_engine.so"
