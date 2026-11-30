#!/usr/bin/env bash
# The Android baseline of the two host-api guards whose cfg! branches macOS never takes (touch-host defaults, private-session statistics, the platform's page-size and key-grid rules): the engine_options snapshots (crates/host-api/src/tests/engine_options.rs) recorded on the device, and the golden_replay_host scenarios (crates/host-api/tests/golden_replay_host.rs) replayed there with what they produce written out. The output is a baseline to compare a later tree against, not a test of today's macOS expected files, which it need not equal.
#
#   host-api-goldens.sh build        cross-compiles both test executables for aarch64-linux-android into target/android-host-tests/ (run it under rbuild; it needs NDK 28.2.13676358)
#   host-api-goldens.sh run <out>    runs them on the msime-api35 emulator, which must be booted, and writes into <out>: engine-options/*.txt, golden-actual/*.json and each executable's exit status
#
# run only addresses emulator serials (emulator-*) and refuses any whose AVD is not msime-api35, so a phone on USB is never touched. It pushes the executables and the repository files the two tests read to /data/local/tmp/msime-host-goldens/<basename of the repository root>/ and removes that directory on exit.
set -euo pipefail
repo_root=$(cd "$(dirname "$0")/../../../.." && pwd)
cd "$repo_root"
target=aarch64-linux-android
binaries="$repo_root/target/android-host-tests"

die() { echo "host-api-goldens.sh: $*" >&2; exit 1; }
usage() { echo "usage: host-api-goldens.sh build | run <out-dir>" >&2; exit 2; }

if command -v timeout >/dev/null 2>&1; then
  tmo=timeout
elif command -v gtimeout >/dev/null 2>&1; then
  tmo=gtimeout
else
  die "needs timeout (coreutils)"
fi

android_sdk=${ANDROID_SDK_ROOT:-${ANDROID_HOME:-$HOME/Library/Android/sdk}}

build() {
  local ndk="$android_sdk/ndk/28.2.13676358" host_tag bin messages
  [[ -d "$ndk" ]] || die "install ndk;28.2.13676358 in $android_sdk first"
  # The NDK ships only darwin-x86_64 and linux-x86_64 host toolchains; the darwin one is universal and runs on Apple silicon (build-core-test.sh does the same).
  case $(uname -s) in
    Darwin) host_tag=darwin-x86_64 ;;
    Linux) host_tag=linux-x86_64 ;;
    *) die "unsupported host $(uname -s)" ;;
  esac
  bin="$ndk/toolchains/llvm/prebuilt/$host_tag/bin"
  export CC_aarch64_linux_android="$bin/${target}28-clang"
  export AR_aarch64_linux_android="$bin/llvm-ar"
  export CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER="$bin/${target}28-clang"
  messages=$(mktemp)
  # shellcheck disable=SC2064 # the file name is fixed now
  trap "rm -f '$messages'" EXIT
  "$tmo" 5400 cargo test -p msime-host-api --target "$target" --lib --test golden_replay_host --no-run --message-format=json >"$messages"
  rm -rf "$binaries"
  mkdir -p "$binaries"
  # Cargo's JSON names each test executable with its target: the library's unit tests (the msime_host_api target built with the test profile) and the golden_replay_host integration test (kind test).
  "$tmo" 60 python3 -I - "$messages" "$binaries" <<'EOF'
import json, shutil, sys
messages, out = sys.argv[1], sys.argv[2]
found = {}
for line in open(messages, encoding="utf-8"):
    if not line.startswith("{"):
        continue
    message = json.loads(line)
    if message.get("reason") != "compiler-artifact" or not message.get("executable"):
        continue
    target = message["target"]
    if target["kind"] == ["test"] and target["name"] == "golden_replay_host":
        found["golden_replay_host"] = message["executable"]
    elif message["profile"]["test"] and target["name"] == "msime_host_api":
        found["host_api_lib"] = message["executable"]
missing = {"host_api_lib", "golden_replay_host"} - found.keys()
if missing:
    sys.exit(f"cargo built no executable for {sorted(missing)}")
for name, path in sorted(found.items()):
    shutil.copy2(path, f"{out}/{name}")
    print(f"{name} <- {path}")
EOF
}

run() {
  local out=$1 adb serial="" candidate name device_root
  adb="$android_sdk/platform-tools/adb"
  [[ -x "$adb" ]] || adb=$(command -v adb) || die "no adb"
  for name in host_api_lib golden_replay_host; do
    [[ -f "$binaries/$name" ]] || die "$binaries/$name is missing; run build first (under rbuild, then pull target/android-host-tests/)"
  done
  for candidate in $("$tmo" 30 "$adb" devices | awk 'NR > 1 && $2 == "device" && $1 ~ /^emulator-/ { print $1 }'); do
    name=$("$tmo" 30 "$adb" -s "$candidate" emu avd name 2>/dev/null | tr -d '\r' | head -1 || true)
    if [[ "$name" == msime-api35 ]]; then
      serial=$candidate
      break
    fi
  done
  [[ -n "$serial" ]] || die "no booted emulator runs the msime-api35 AVD"
  [[ $("$tmo" 30 "$adb" -s "$serial" shell getprop sys.boot_completed | tr -d '\r') == 1 ]] || die "$serial has not finished booting"
  device_root="/data/local/tmp/msime-host-goldens/$(basename "$repo_root")"
  [[ "$device_root" =~ ^/data/local/tmp/msime-host-goldens/[A-Za-z0-9._-]+$ ]] || die "unsupported repository directory name $(basename "$repo_root")"
  # shellcheck disable=SC2064 # the serial and the directory are fixed now
  trap "\"$tmo\" 60 \"$adb\" -s $serial shell rm -rf $device_root >/dev/null 2>&1 || true; \"$tmo\" 30 \"$adb\" -s $serial shell rmdir /data/local/tmp/msime-host-goldens >/dev/null 2>&1 || true" EXIT
  "$tmo" 60 "$adb" -s "$serial" shell rm -rf "$device_root"
  "$tmo" 60 "$adb" -s "$serial" shell mkdir -p "$device_root/bin" "$device_root/repo" "$device_root/tmp" "$device_root/out/engine-options" "$device_root/out/golden-actual"
  for name in host_api_lib golden_replay_host; do
    "$tmo" 300 "$adb" -s "$serial" push "$binaries/$name" "$device_root/bin/$name" >/dev/null
    "$tmo" 30 "$adb" -s "$serial" shell chmod 700 "$device_root/bin/$name"
  done
  # Every repository file the two tests read: the host goldens (scenarios and expected records for golden_replay_host, the engine-options snapshots beside them) and the released preference documents engine_options creates sessions from.
  local relative
  for relative in crates/host-api/tests/golden crates/client-core/tests/fixtures/released-preferences; do
    "$tmo" 60 "$adb" -s "$serial" shell mkdir -p "$device_root/repo/$(dirname "$relative")"
    "$tmo" 600 "$adb" -s "$serial" push "$repo_root/$relative" "$device_root/repo/$(dirname "$relative")/" >/dev/null
  done
  local environment="TMPDIR=$device_root/tmp MSIME_HOST_TEST_REPO=$device_root/repo"
  echo "host_api_lib tests::engine_options:: on $serial" >&2
  "$tmo" 1800 "$adb" -s "$serial" shell "cd $device_root/tmp && $environment MSIME_ENGINE_OPTIONS_RECORD=1 MSIME_ENGINE_OPTIONS_OUT=$device_root/out/engine-options $device_root/bin/host_api_lib tests::engine_options:: >&2; echo \$? > $device_root/out/host_api_lib.status" >&2
  echo "golden_replay_host on $serial" >&2
  "$tmo" 1800 "$adb" -s "$serial" shell "cd $device_root/tmp && $environment MSIME_HOST_GOLDEN_ACTUAL=$device_root/out/golden-actual $device_root/bin/golden_replay_host >&2; echo \$? > $device_root/out/golden_replay_host.status" >&2
  mkdir -p "$out"
  [[ -z $(ls -A "$out") ]] || die "$out is not empty"
  "$tmo" 600 "$adb" -s "$serial" pull "$device_root/out/engine-options" "$out/" >/dev/null
  "$tmo" 600 "$adb" -s "$serial" pull "$device_root/out/golden-actual" "$out/" >/dev/null
  for name in host_api_lib golden_replay_host; do
    "$tmo" 60 "$adb" -s "$serial" pull "$device_root/out/$name.status" "$out/$name.status" >/dev/null
    echo "$name exit status $(tr -d '\r\n' < "$out/$name.status")" >&2
  done
}

case "${1:-}" in
  build) [[ $# -eq 1 ]] || usage; build ;;
  run) [[ $# -eq 2 ]] || usage; run "$2" ;;
  *) usage ;;
esac
