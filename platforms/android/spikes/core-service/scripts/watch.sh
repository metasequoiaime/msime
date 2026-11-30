#!/usr/bin/env bash
# Guard against other users of the emulator during a measure.sh run: every 30 s it records the third-party packages, the default input method and the process list entries of any package other than the spike and the product, so a run that someone else's test touched can be found and discarded.
#
#   watch.sh <emulator serial> <out file> <seconds>
set -euo pipefail
serial=$1 out=$2 seconds=$3
[[ "$serial" == emulator-* ]] || { echo "only emulator serials are allowed" >&2; exit 1; }
adb=${ADB:-$HOME/Library/Android/sdk/platform-tools/adb}
end=$(( $(date +%s) + seconds ))
while (( $(date +%s) < end )); do
  packages=$("$adb" -s "$serial" shell pm list packages -3 | tr -d '\r' | sort | tr '\n' ' ')
  ime=$("$adb" -s "$serial" shell settings get secure default_input_method | tr -d '\r')
  foreign=$("$adb" -s "$serial" shell ps -A -o NAME | tr -d '\r' | grep -E '^app\.msime' | grep -vE '^app\.msime\.(spike\.coreservice|android)(:|$)' | tr '\n' ' ' || true)
  echo "$(date +%s) ime=$ime foreign=[$foreign] packages=[$packages]" >> "$out"
  sleep 30
done
