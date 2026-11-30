#!/usr/bin/env bash
# 在专用测试 AVD 上运行实际 Go 账号/匿名存储、宿主锁、接管、令牌回退、头像和云设置测试；不安装应用，不访问真实账号目录。
set -euo pipefail
repo_root=$(cd "$(dirname "$0")/../../../.." && pwd)
cd "$repo_root"
sdk=${ANDROID_SDK_ROOT:-${ANDROID_HOME:-$HOME/Library/Android/sdk}}
binary="$repo_root/target/android/go-account-store-arm64.test"

die() { echo "go-account-store.sh: $*" >&2; exit 1; }
if command -v timeout >/dev/null 2>&1; then tmo=timeout; else tmo=gtimeout; fi

build() {
  mkdir -p target/android
  GOOS=android GOARCH=arm64 CGO_ENABLED=0 go test -c -buildmode=pie -o "$binary" ./core/account
}

run() {
  local serial=$1 adb="$sdk/platform-tools/adb" reply name abi base device_root
  [[ "$serial" =~ ^emulator-[0-9]+$ ]] || die "only emulator serials are accepted"
  [[ -f "$binary" ]] || die "build the arm64 Android test executable first"
  reply=$("$tmo" 30 "$adb" -s "$serial" emu avd name)
  name=${reply%%$'\n'*}; name=${name%$'\r'}
  [[ "$name" == msime-client-test || "$name" == msime-client-test-api* || "$name" == msime-go-account-api* ]] || die "refusing a non-test AVD"
  reply=$("$tmo" 30 "$adb" -s "$serial" shell getprop sys.boot_completed)
  [[ "${reply//$'\r'/}" == 1 ]] || die "test AVD has not booted"
  abi=$("$tmo" 30 "$adb" -s "$serial" shell getprop ro.product.cpu.abi)
  [[ "${abi//$'\r'/}" == arm64-v8a ]] || die "test executable requires arm64-v8a"
  base=$(basename "$repo_root")
  [[ "$base" =~ ^[A-Za-z0-9._-]+$ ]] || die "unsupported worktree basename"
  device_root="/data/local/tmp/msime-go-account/$base"
  cleanup() {
    local result=$?
    trap - EXIT INT TERM
    "$tmo" 30 "$adb" -s "$serial" shell rm -rf "$device_root" >/dev/null 2>&1 || true
    exit "$result"
  }
  trap cleanup EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  "$tmo" 30 "$adb" -s "$serial" shell mkdir -p "$device_root/bin" "$device_root/tmp" "$device_root/repo/core/account" "$device_root/repo/shared/contracts/account-session-layouts"
  "$tmo" 180 "$adb" -s "$serial" push "$binary" "$device_root/bin/account-store.test" >/dev/null
  "$tmo" 30 "$adb" -s "$serial" shell chmod 700 "$device_root/bin/account-store.test"
  "$tmo" 30 "$adb" -s "$serial" push shared/contracts/account-session-layouts/cases.json "$device_root/repo/shared/contracts/account-session-layouts/cases.json" >/dev/null
  "$tmo" 180 "$adb" -s "$serial" shell "cd $device_root/repo/core/account && TMPDIR=$device_root/tmp GOMAXPROCS=2 $device_root/bin/account-store.test -test.run='^Test(FileSessionStore|AdoptLegacySession|HostSessionStore|Anonymous|SharedAccessToken|Avatar|Preference)' -test.timeout=120s -test.v"
  cleanup
}

case "${1:-}" in
  build) [[ $# == 1 ]] || die "usage: go-account-store.sh build | run <emulator-serial>"; build ;;
  run) [[ $# == 2 ]] || die "usage: go-account-store.sh run <emulator-serial>"; run "$2" ;;
  *) die "usage: go-account-store.sh build | run <emulator-serial>" ;;
esac
