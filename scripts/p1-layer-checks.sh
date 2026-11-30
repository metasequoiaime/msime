#!/usr/bin/env bash
# The contract checks every P1 work package runs instead of scripts/run-checks.sh.
#
# Usage: scripts/p1-layer-checks.sh [--allow <check>]...
#
# Inside a P1 layer two generated contracts are stale by design: shared/contracts/host-api-inventory/exports.json records the Rust line of every export (its README, "Producing and checking it"), and the persisted-state inventory re-anchors call sites only within a file (scripts/gen-persisted-state-inventory.py, the re-anchoring in main). The main session regenerates both once per layer, after merging. So this script regenerates them in the working tree, runs run-checks.sh against that tree, and then puts both back with git checkout whatever happened (normal exit, failure, Ctrl-C or TERM), so a package never stages a regenerated file by accident.
#
# Steps, in order:
#
# 1. Refuse to start (exit 2) when exports.json or shared/contracts/persisted-state has uncommitted changes: the restore at the end would destroy them. A package never edits these files, so changes there are either an interrupted earlier run (restore with the git checkout this script prints) or a mistake.
# 2. Fail when crates/host-api/include/msime_client.h differs from the P1 base commit 4384f7f2 (working tree included). P1 keeps that header byte-identical.
# 3. Regenerate the two inventories in the tree: `python3 -I scripts/gen-host-api-inventory.py` and `python3 scripts/gen-persisted-state-inventory.py --write`.
# 4. Run `bash scripts/run-checks.sh`, its whole output saved in target/p1-layer-checks.log.
# 5. Read the `FAIL: <name>` lines run-checks prints (its fail(), which writes the check's file name without test- and .py, dashes turned into spaces). A FAIL line counts only when it ends the section of the check it names; a run-checks failure this script cannot attribute to a check fails as unknown.
# 6. Exit 1 when any failed check is not named by --allow. --allow takes the file-name form, for example `--allow persisted-state-inventory` for scripts/test-persisted-state-inventory.py, and a name with no such file is a usage error. Every failed check's section is printed in full, allowed or not, so a package can quote it.
#
# Every subprocess runs under coreutils timeout (gtimeout where that is its name). Exit codes: 0 every check passed or failed with permission, 1 a check or gate failed, 2 a usage or environment error.

set -uo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) || exit 2
cd "$repo_root" || exit 2

base_commit=4384f7f2
header=crates/host-api/include/msime_client.h
generated=(shared/contracts/host-api-inventory/exports.json shared/contracts/persisted-state)
log=target/p1-layer-checks.log
generator_seconds=300
checks_seconds=${P1_LAYER_CHECKS_SECONDS:-900}

usage() {
  echo "usage: scripts/p1-layer-checks.sh [--allow <check>]...  (check = scripts/test-<check>.py)" >&2
  exit 2
}

allowed=()
while [ $# -gt 0 ]; do
  case "$1" in
    --allow)
      [ $# -ge 2 ] || usage
      name=$2
      name=${name#test-}
      name=${name%.py}
      if [ ! -f "scripts/test-$name.py" ]; then
        echo "p1-layer-checks: --allow $2: scripts/test-$name.py does not exist" >&2
        exit 2
      fi
      allowed+=("$name")
      shift 2
      ;;
    -h | --help) usage ;;
    *) usage ;;
  esac
done

if command -v timeout >/dev/null 2>&1; then
  timeout_cmd=timeout
elif command -v gtimeout >/dev/null 2>&1; then
  timeout_cmd=gtimeout
else
  echo "p1-layer-checks: needs coreutils timeout (or gtimeout) on PATH" >&2
  exit 2
fi

# Children run in the background and are waited for, so a TERM or Ctrl-C reaches the trap at once instead of after the running check finishes; the trap stops the child (timeout passes the signal on to its command) before restoring.
child=
run_bounded() {
  local seconds=$1
  shift
  "$timeout_cmd" "$seconds" "$@" 3>&- 4>&- &
  child=$!
  wait "$child"
  local status=$?
  child=
  return "$status"
}

# The trap can fire while a redirected child runs, and a trap runs inside that redirection; it writes to the descriptors the script started with.
exec 3>&1 4>&2
restored=0
restore() {
  [ "$restored" -eq 1 ] && return 0
  restored=1
  if [ -n "$child" ]; then
    kill -TERM "$child" 2>/dev/null
    wait "$child" 2>/dev/null
    child=
  fi
  if ! "$timeout_cmd" 60 git checkout -- "${generated[@]}"; then
    echo "p1-layer-checks: could not restore ${generated[*]}; run: git checkout -- ${generated[*]}" >&4
    return 1
  fi
  echo "p1-layer-checks: restored ${generated[*]}" >&3
}
on_signal() {
  echo "p1-layer-checks: interrupted by $1" >&4
  restore
  trap - EXIT
  exit "$2"
}

# 1. Nothing of a package's own may be lost to the restore.
dirty=$("$timeout_cmd" 60 git status --porcelain -- "${generated[@]}") || { echo "p1-layer-checks: git status failed" >&2; exit 2; }
if [ -n "$dirty" ]; then
  echo "p1-layer-checks: these generated contracts have uncommitted changes, which the restore at the end would discard:" >&2
  printf '%s\n' "$dirty" >&2
  echo "If they are left over from an interrupted run, restore them with: git checkout -- ${generated[*]}" >&2
  exit 2
fi

# 2. The client header stays as it was at the P1 base.
if ! "$timeout_cmd" 60 git cat-file -e "$base_commit^{commit}" 2>/dev/null; then
  echo "p1-layer-checks: the P1 base commit $base_commit is not in this repository" >&2
  exit 2
fi
"$timeout_cmd" 60 git diff --quiet "$base_commit" -- "$header"
case $? in
  0) echo "p1-layer-checks: $header is unchanged since $base_commit" ;;
  1)
    echo "p1-layer-checks: FAIL $header differs from $base_commit:" >&2
    "$timeout_cmd" 60 git --no-pager diff --stat "$base_commit" -- "$header" >&2
    exit 1
    ;;
  *) echo "p1-layer-checks: git diff on $header failed" >&2; exit 2 ;;
esac

# A restore that fails turns any exit into a failure.
trap 'restore || exit 1' EXIT
trap 'on_signal INT 130' INT
trap 'on_signal TERM 143' TERM

# 3. Regenerate the layer-end artifacts in the tree.
mkdir -p target
if ! run_bounded "$generator_seconds" python3 -I scripts/gen-host-api-inventory.py >target/p1-layer-checks-gen.log 2>&1 ||
  ! run_bounded "$generator_seconds" python3 scripts/gen-persisted-state-inventory.py --write >>target/p1-layer-checks-gen.log 2>&1; then
  echo "p1-layer-checks: FAIL regenerating the inventories:" >&2
  cat target/p1-layer-checks-gen.log >&2
  exit 1
fi
echo "p1-layer-checks: regenerated $(grep -c '^wrote ' target/p1-layer-checks-gen.log) inventory file(s) in the tree"

# 4. The contract checks.
echo "p1-layer-checks: running scripts/run-checks.sh (output in $log)"
run_bounded "$checks_seconds" bash scripts/run-checks.sh >"$log" 2>&1
checks_status=$?
if [ "$checks_status" -eq 124 ]; then
  echo "p1-layer-checks: FAIL run-checks.sh did not finish within ${checks_seconds}s" >&2
  exit 1
fi

# 5. Attribute run-checks' failures. Each line printed is "<name>" for a failed check, or "registry: <text>" for a failure of the registry phase.
failed=$(awk '
  /^=== .* ===$/ { section = substr($0, 5, length($0) - 8); next }
  /^FAIL: / {
    text = substr($0, 7)
    if (text == section) print text
    else if (section == "contract check registry" && text ~ /^special check /) print "registry: " text
  }
' "$log")

if [ "$checks_status" -eq 0 ]; then
  echo "p1-layer-checks: run-checks.sh passed"
  exit 0
fi
if [ -z "$failed" ]; then
  echo "p1-layer-checks: FAIL run-checks.sh exited $checks_status without a FAIL line this script can attribute to a check; the end of $log:" >&2
  tail -n 40 "$log" >&2
  exit 1
fi

# 6. Compare with --allow and print each failed check in full.
not_allowed=()
allowed_failed=()
while IFS= read -r name; do
  [ -n "$name" ] || continue
  is_allowed=0
  for allow in ${allowed[@]+"${allowed[@]}"}; do
    [ "$name" = "${allow//-/ }" ] && is_allowed=1
  done
  if [ "$is_allowed" -eq 1 ]; then
    allowed_failed+=("$name")
    verdict="allowed by --allow"
  else
    not_allowed+=("$name")
    verdict="NOT allowed"
  fi
  printf '\n---- failed check: %s (%s) ----\n' "$name" "$verdict"
  case "$name" in
    "registry: "*) awk '/^=== contract check registry ===$/ { on = 1 } on && /^=== / && !/registry/ { exit } on' "$log" ;;
    *) awk -v want="=== $name ===" '$0 == want { on = 1; print; next } on && (/^=== .* ===$/ || /^run-checks: /) { exit } on' "$log" ;;
  esac
done <<<"$failed"
echo

if [ "${#not_allowed[@]}" -gt 0 ]; then
  echo "p1-layer-checks: FAIL ${#not_allowed[@]} check(s) failed without --allow: $(printf '%s; ' "${not_allowed[@]}")" >&2
  exit 1
fi
echo "p1-layer-checks: passed; failures allowed by --allow: $(printf '%s; ' "${allowed_failed[@]}")"
exit 0
