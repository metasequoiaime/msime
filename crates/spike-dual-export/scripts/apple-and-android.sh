#!/usr/bin/env bash
# WP0-D on the Studio's own targets: the macOS release profile, iOS (device), and Android arm64 through the NDK's clang, each inspected with llvm-nm for what the shared library exports and what the static library defines.
#
#   rbuild bash crates/spike-dual-export/scripts/apple-and-android.sh
set -euo pipefail
repo_root=$(cd "$(dirname "$0")/../../.." && pwd)
cd "$repo_root"
nm=/opt/homebrew/opt/llvm/bin/llvm-nm
ndk=$HOME/Library/Android/sdk/ndk/28.2.13676358
grep -o 'msime_engine_[a-z_0-9]*(' crates/engine-capi/include/msime_engine.h | tr -d '(' | sort -u > target/wp0d/header.txt
"$nm" --version | head -2
# check <label> <shared library> <static library> [symbol prefix]
check() {
  local label=$1 shared=$2 static=$3 prefix=${4:-}
  "$nm" --extern-only --defined-only "$shared" | awk -v p="${prefix}msime_" '$2=="T" && index($3, p)==1 {print $3}' | sed "s/^$prefix//" | sort > target/wp0d/shared.txt
  "$nm" --extern-only --defined-only "$static" 2>/dev/null | awk -v p="${prefix}msime_" '$2=="T" && index($3, p)==1 {print $3}' | sed "s/^$prefix//" | sort > target/wp0d/static.txt
  echo "== $label: shared exports msime_engine_ $(grep -c ^msime_engine_ target/wp0d/shared.txt), msime_client_ $(grep -c ^msime_client_ target/wp0d/shared.txt); static defines msime_engine_ $(grep -c ^msime_engine_ target/wp0d/static.txt), msime_client_ $(grep -c ^msime_client_ target/wp0d/static.txt)"
  grep ^msime_engine_ target/wp0d/shared.txt | diff target/wp0d/header.txt - && echo "   shared library exports match the header"
  grep ^msime_engine_ target/wp0d/static.txt | diff target/wp0d/header.txt - && echo "   static library defines match the header"
}
mkdir -p target/wp0d
cargo build -p spike-dual-export --release
check "aarch64-apple-darwin release" target/release/libspike_dual_export.dylib target/release/libspike_dual_export.a _
cargo build -p spike-dual-export --target aarch64-apple-ios
check "aarch64-apple-ios debug" target/aarch64-apple-ios/debug/libspike_dual_export.dylib target/aarch64-apple-ios/debug/libspike_dual_export.a _
clang_dir=$ndk/toolchains/llvm/prebuilt/darwin-x86_64/bin
env CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER="$clang_dir/aarch64-linux-android26-clang" \
  CC_aarch64_linux_android="$clang_dir/aarch64-linux-android26-clang" \
  AR_aarch64_linux_android="$clang_dir/llvm-ar" \
  cargo build -p spike-dual-export --target aarch64-linux-android
check "aarch64-linux-android debug" target/aarch64-linux-android/debug/libspike_dual_export.so target/aarch64-linux-android/debug/libspike_dual_export.a
