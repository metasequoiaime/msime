#!/usr/bin/env bash
# The whole WP0-F run on one emulator, after device.sh setup: for each configuration (spike :core variant, spike in-:ime variant, product IME) PSS idle, PSS after typing, (:core only) SIGKILL reconnects, then one hour with the keyboard hidden under rotating memory pressure.
#
#   measure.sh <emulator serial> <out dir> [typing seconds] [hidden seconds] [configs...]
set -euo pipefail
serial=$1 out=$2
typing=${3:-600}
hidden=${4:-3600}
shift 4 || shift $#
configs=("$@")
(( ${#configs[@]} )) || configs=(core inproc product)
here=$(cd "$(dirname "$0")" && pwd)
device() { bash "$here/device.sh" "$1" "$serial" "${@:2}"; }
adb=${ADB:-$HOME/Library/Android/sdk/platform-tools/adb}
a() { "$adb" -s "$serial" "$@"; }
spike=app.msime.spike.coreservice
mkdir -p "$out"
stamp() { echo "$(date '+%Y-%m-%dT%H:%M:%S%z') $* (host load: $(sysctl -n vm.loadavg))" | tee -a "$out/run.log"; }

{
  echo "serial=$serial"
  echo "fingerprint=$(a shell getprop ro.build.fingerprint | tr -d '\r')"
  echo "sdk=$(a shell getprop ro.build.version.sdk | tr -d '\r')"
  a shell cat /proc/meminfo | tr -d '\r' | head -3
  a shell cat /proc/swaps | tr -d '\r'
  a shell getprop | tr -d '\r' | grep -E 'lmk|lowmemorykiller|dalvik.vm.heap(growthlimit|size)' || true
  echo "spike=$(a shell dumpsys package $spike | tr -d '\r' | grep -m1 versionName)"
  echo "product=$(a shell dumpsys package app.msime.android | tr -d '\r' | grep -m1 versionName)"
} > "$out/environment.txt"

for config in "${configs[@]}"; do
  case "$config" in
  core) ime=$spike/.CoreImeService; snap=("$spike:ime" "$spike:core" "$spike"); watch=("$spike:ime" "$spike:core") ;;
  inproc) ime=$spike/.InProcessImeService; snap=("$spike:ime" "$spike"); watch=("$spike:ime") ;;
  product) ime=app.msime.android/.MSIMEInputService; snap=(app.msime.android:ime app.msime.android "$spike"); watch=(app.msime.android:ime) ;;
  *) echo "unknown config $config" >&2; exit 1 ;;
  esac
  dir=$out/$config
  mkdir -p "$dir"
  stamp "$config: start"
  a shell am force-stop app.msime.android
  a shell am force-stop $spike
  device select "$ime" >/dev/null
  a logcat -c
  device show
  sleep 20
  if [[ "$config" == product ]]; then
    keys=$here/product-keys-1080x2400.json
  else
    device keys "$dir/keys.json" >/dev/null
    keys=$dir/keys.json
  fi
  a shell input keyevent KEYCODE_HOME
  sleep 60
  stamp "$config: idle snapshot (keyboard shown once, then 60 s hidden)"
  device snapshot "$dir" idle "${snap[@]}"
  device show
  sleep 5
  stamp "$config: typing $typing s"
  device type "$keys" "$typing" | tail -2 | tee -a "$out/run.log"
  stamp "$config: typed snapshot (keyboard shown)"
  device snapshot "$dir" typed "${snap[@]}"
  a logcat -d -v epoch -s CoreSpike:I | tr -d '\r' > "$dir/typing-log.txt"
  if [[ "$config" == core ]]; then
    stamp "$config: reconnects"
    # 150 s apart so that ActivityManager's restart backoff has reset before the next kill (it multiplies the delay by 4 for a death within 60 s of a restart, the dry run showed 1, 4, 16, 64 s at 60 s spacing).
    device reconnect "$dir/reconnect-wait" 5 150 wait | tee -a "$out/run.log"
    device reconnect "$dir/reconnect-rebind" 5 150 rebind | tee -a "$out/run.log"
    a shell am force-stop $spike
    device select "$ime" >/dev/null
    device show
    sleep 15
  fi
  stamp "$config: hidden $hidden s"
  device hidden "$dir/hidden" "$hidden" "${watch[@]}" | tee -a "$out/run.log"
  stamp "$config: after-hidden snapshot"
  device snapshot "$dir" after-hidden "${snap[@]}"
done
stamp "done"
