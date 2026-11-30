#!/usr/bin/env bash
# Device steps of the WP0-F measurements. Every adb call names the device with -s; pass an emulator serial only.
#
#   device.sh setup     <serial> <dictionary dir> <spike apk> <product apk>   install both apps, copy the dictionaries into the spike's files/resources, bootstrap the product
#   device.sh select    <serial> <ime id>                                     make <ime id> the current input method (switches away first so the system binds it again)
#   device.sh show      <serial>                                              start the spike's editor so the current keyboard is shown
#   device.sh keys      <serial> <out json> [x y]                             spike keyboard: tap once to calibrate, write the key centers; product keyboard: pass nothing and write the file yourself
#   device.sh type      <serial> <key json> <seconds>                         tap a fixed pinyin corpus on the shown keyboard for <seconds>
#   device.sh snapshot  <serial> <out dir> <label> <process...>                dumpsys meminfo, oom_score_adj and /proc/meminfo for each named process
#   device.sh hidden    <serial> <out dir> <seconds> <process...>              keyboard hidden (launcher in front), memory-pressure cycles, pid samples every 5 s
#   device.sh reconnect <serial> <out dir> <count> <spacing seconds> [rebind] kill :core with SIGKILL <count> times and collect the IME's reconnect events; with rebind, CoreImeService unbinds and binds again on disconnect
#   device.sh cleanup   <serial>                                              uninstall the spike app
set -euo pipefail
adb=${ADB:-$HOME/Library/Android/sdk/platform-tools/adb}
spike_package=app.msime.spike.coreservice

command=$1
serial=$2
shift 2
[[ "$serial" == emulator-* ]] || { echo "only emulator serials are allowed, got $serial" >&2; exit 1; }
a() { "$adb" -s "$serial" "$@"; }

ui_dump() {
  a shell uiautomator dump /data/local/tmp/wp0f-ui.xml >/dev/null 2>&1 || return 1
  a shell cat /data/local/tmp/wp0f-ui.xml
  a shell rm -f /data/local/tmp/wp0f-ui.xml
}

# Taps the center of the first node in the dump on stdin whose attributes match the grep -E pattern.
tap_node() {
  local bounds
  bounds=$(grep -oE "<node [^>]*$1[^>]*>" | head -1 | grep -oE 'bounds="\[[0-9]+,[0-9]+\]\[[0-9]+,[0-9]+\]"' || true)
  [[ "$bounds" =~ \[([0-9]+),([0-9]+)\]\[([0-9]+),([0-9]+)\] ]] || return 1
  a shell input tap $(( (BASH_REMATCH[1] + BASH_REMATCH[3]) / 2 )) $(( (BASH_REMATCH[2] + BASH_REMATCH[4]) / 2 ))
}

pid_of() {
  a shell pidof "$1" 2>/dev/null | tr -d '\r' || true
}

case "$command" in
setup)
  dictionaries=$1 spike_apk=$2 product_apk=$3
  a root >/dev/null
  a wait-for-device
  a uninstall "$spike_package" >/dev/null 2>&1 || true
  a install -g "$spike_apk" >/dev/null
  a shell run-as "$spike_package" mkdir -p files/resources
  for file in "$dictionaries"/*; do
    a shell "run-as $spike_package sh -c 'cat > files/resources/$(basename "$file")'" < "$file"
  done
  a shell run-as "$spike_package" ls -l files/resources
  # A clean product install, so state left in the AVD's data image by earlier sessions does not carry over.
  a uninstall app.msime.android >/dev/null 2>&1 || true
  a install -g "$product_apk" >/dev/null
  a shell am start -W -n app.msime.android/app.msime.android.home.HomeActivity >/dev/null
  settled=0
  for _ in $(seq 1 120); do
    sleep 1
    ui=$(ui_dump) || { settled=0; continue; }
    if grep -q '词库准备失败' <<<"$ui"; then echo "product bootstrap failed" >&2; exit 1; fi
    if grep -q 'onboarding_skip' <<<"$ui"; then settled=0; tap_node 'onboarding_skip' <<<"$ui" || true; continue; fi
    if grep -q '下载整句增强模型' <<<"$ui"; then settled=0; tap_node 'text="以后再说"' <<<"$ui" || true; continue; fi
    if grep -q '试用键盘' <<<"$ui" && ! grep -q '正在准备词库' <<<"$ui" && ! grep -q 'home_intro' <<<"$ui"; then
      settled=$((settled + 1))
      (( settled >= 2 )) && break
    else
      settled=0
    fi
  done
  (( settled >= 2 )) || { echo "product bootstrap timed out" >&2; exit 1; }
  a shell input keyevent KEYCODE_HOME
  echo "setup done"
  ;;
select)
  ime=$1
  a shell ime enable "$ime" >/dev/null
  # Selecting the input method that is already current is a no-op, and after a reinstall or force-stop the system does not bind it again until the selection changes.
  for other in $(a shell ime list -s | tr -d '\r'); do
    if [[ "$other" != "$ime" ]]; then a shell ime set "$other" >/dev/null; break; fi
  done
  a shell ime set "$ime"
  ;;
show)
  a shell am start -W -n "$spike_package/.EditorActivity" >/dev/null
  ;;
keys)
  out=$1
  a logcat -c
  # Any touch on the keyboard calibrates (SpikeImeBase.calibrate); 80 % of the screen height is inside the keyboard on both emulators. The key it happens to press only adds a letter to the editor.
  line=""
  for _ in $(seq 1 20); do
    a shell input tap 540 "$(a shell wm size | tr -d '\r' | sed -E 's/.* [0-9]+x([0-9]+)$/\1/' | awk '{print int($1 * 0.80)}')"
    sleep 1
    line=$(a logcat -d -s CoreSpike:I | grep '"calibrated":true' | tail -1 || true)
    [[ -n "$line" ]] && break
  done
  [[ -n "$line" ]] || { echo "no calibrated key positions" >&2; exit 1; }
  sed -E 's/^[^{]*//' <<<"$line" > "$out"
  echo "keys written to $out"
  ;;
type)
  keys=$1 seconds=$2
  # Pinyin for common words, one word per space, about 5.6 letters a word; a backspace after every fifth word.
  corpus="nihao women zhongguo jintian tianqi henhao shuru fangfa shijie pengyou xiexie gongzuo xuexi dianhua mingtian wanshang zaijian shenme shihou keyi meiyou zhidao xianzai yijing kaishi wenti renshi difang shijian shiqing"
  script=$(mktemp "${TMPDIR:-/tmp}/wp0f-type.XXXXXX")
  {
    echo "end=\$((\$(date +%s) + $seconds))"
    echo 'n=0'
    echo 'while [ $(date +%s) -lt $end ]; do'
    count=0
    for word in $corpus; do
      for (( i = 0; i < ${#word}; i++ )); do
        letter=${word:i:1}
        echo "input tap $(jq -r ".keys[\"$letter\"] | join(\" \")" "$keys")"
      done
      count=$((count + 1))
      if (( count % 5 == 0 )); then echo "input tap $(jq -r '.keys.backspace | join(" ")' "$keys")"; fi
      echo "input tap $(jq -r '.keys.space | join(" ")' "$keys")"
      echo 'n=$((n + 1)); [ $(date +%s) -lt $end ] || break'
    done
    echo 'done'
    echo 'echo "words=$n"'
  } > "$script"
  a push "$script" /data/local/tmp/wp0f-type.sh >/dev/null
  rm -f "$script"
  started=$(date +%s)
  a shell sh /data/local/tmp/wp0f-type.sh
  a shell rm -f /data/local/tmp/wp0f-type.sh
  echo "typed for $(( $(date +%s) - started )) s"
  ;;
snapshot)
  out=$1 label=$2
  shift 2
  mkdir -p "$out"
  {
    echo "### $label $(date '+%Y-%m-%dT%H:%M:%S%z') $serial"
    a shell cat /proc/meminfo | head -5
    for process in "$@"; do
      pid=$(pid_of "$process")
      if [[ -z "$pid" ]]; then
        echo "## $process: not running"
        continue
      fi
      echo "## $process pid=$pid oom_score_adj=$(a shell cat /proc/"$pid"/oom_score_adj | tr -d '\r')"
      a shell dumpsys meminfo "$pid"
    done
  } | tr -d '\r' > "$out/$label.txt"
  grep -E '^## |TOTAL PSS|TOTAL:|^ +TOTAL ' "$out/$label.txt" || true
  ;;
hidden)
  out=$1 seconds=$2
  shift 2
  mkdir -p "$out"
  a shell input keyevent KEYCODE_HOME
  sleep 5
  mkdir -p "$out/tmp"
  # All buffers: the events buffer (am_proc_died, am_kill) is not cleared by a plain logcat -c.
  a logcat -b all -c
  # adb itself in the background, not the a() wrapper: $! must be adb's pid, or the kill below leaves adb logcat running.
  "$adb" -s "$serial" logcat -b all -v epoch > "$out/tmp/logcat-all.txt" &
  logcat_pid=$!
  trap 'kill $logcat_pid 2>/dev/null || true' EXIT INT TERM
  end=$(( $(date +%s) + seconds ))
  cycle=0
  # Pressure depth rotates per cycle, the same sequence for every configuration: the calibration cycles showed that a target of 100 MB kills everything down to the foreground app on both emulators every time, and 250 MB kills nothing on API 28 but reaches the IME on API 35.
  targets=(400 300 250 200 150)
  sample() {
    local now line
    now=$(date +%s)
    line="$now"
    for process in "$@"; do line="$line $process=$(pid_of "$process" | tr ' ' ',')"; done
    echo "$line" >> "$out/pids.txt"
  }
  while (( $(date +%s) < end )); do
    cycle=$((cycle + 1))
    target=${targets[$(( (cycle - 1) % ${#targets[@]} ))]}
    echo "$(date +%s) cycle $cycle target_mb $target" >> "$out/cycles.txt"
    # One pressure cycle: the hog fills memory in 4 MB steps until availMem < target (or 1800 MB allocated), holds 20 s, ends itself.
    a shell am start -n "$spike_package/.HogActivity" --ei target_mb "$target" --ei step_mb 4 --ei cap_mb 1800 --ei hold_s 20 >/dev/null
    for _ in $(seq 1 24); do
      sample "$@"
      sleep 5
      [[ -n "$(pid_of "$spike_package:hog")" ]] || break
    done
    a shell input keyevent KEYCODE_HOME
    # Quiet period between cycles: two minutes of samples with the launcher in front.
    for _ in $(seq 1 24); do
      sample "$@"
      sleep 5
      (( $(date +%s) < end )) || break
    done
  done
  kill $logcat_pid 2>/dev/null || true
  trap - EXIT INT TERM
  tr -d '\r' < "$out/tmp/logcat-all.txt" | grep -E 'CoreSpike|has died|lowmemorykiller|am_kill|am_proc_died|Scheduling restart of crashed service|Start proc [0-9]+:(app\.msime|com\.android\.inputmethod)' > "$out/logcat-filtered.txt" || true
  echo "cycles=$cycle"
  ;;
reconnect)
  out=$1 count=$2 spacing=$3 strategy=${4:-wait}
  mkdir -p "$out"
  if [[ "$strategy" == rebind ]]; then
    a shell run-as "$spike_package" touch files/rebind-on-disconnect
  else
    a shell run-as "$spike_package" rm -f files/rebind-on-disconnect
  fi
  # The IME reads the flag in onCreate: start a fresh :ime (and :core) so it applies.
  a shell am force-stop "$spike_package"
  bash "$0" select "$serial" "$spike_package/.CoreImeService" >/dev/null
  bash "$0" show "$serial"
  sleep 15
  a logcat -c
  for i in $(seq 1 "$count"); do
    pid=$(pid_of "$spike_package:core")
    [[ -n "$pid" ]] || { echo "kill $i: :core not running" >> "$out/reconnect-kills.txt"; sleep "$spacing"; continue; }
    echo "kill $i: pid $pid at $(a shell cat /proc/uptime | tr -d '\r')" >> "$out/reconnect-kills.txt"
    a shell kill -9 "$pid"
    sleep "$spacing"
  done
  a logcat -d -v epoch -s CoreSpike:I ActivityManager:I ActivityManager:W | tr -d '\r' | grep -E 'core_|Scheduling restart|Start proc [0-9]+:app.msime.spike.coreservice:core|has died' > "$out/reconnect-log.txt" || true
  a shell run-as "$spike_package" rm -f files/rebind-on-disconnect
  echo "reconnects ($strategy): $(grep -c core_reconnected "$out/reconnect-log.txt" || true)"
  grep -oE '"disconnect_to_first_reply_ms":[0-9]+' "$out/reconnect-log.txt" || true
  ;;
cleanup)
  a uninstall "$spike_package"
  ;;
*)
  echo "unknown command $command" >&2
  exit 1
  ;;
esac
