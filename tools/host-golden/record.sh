#!/usr/bin/env bash
# Re-records host-level goldens through the C ABI. Usage, from the repository root: [HOST_GOLDEN_OUT=<dir>] tools/host-golden/record.sh [scenario-name ...]
# HOST_GOLDEN_OUT (default crates/host-api/tests/golden/expected) is where the records go. Through rbuild use target/host-golden/expected: target/ is excluded from rbuild's mirror, so another session syncing the same work tree cannot overwrite the records before --pull copies them back.
# Builds libmsime_host_api (release, default features) and the recorder, then runs one recorder process per scenario so no process-global state carries from one scenario into the next. Every temporary root lives under one mktemp -d that is removed on exit.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
golden=$repo/crates/host-api/tests/golden
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tmo=$(command -v timeout || command -v gtimeout)

cargo build --release --locked -p msime-host-api --manifest-path "$repo/Cargo.toml"
cmake -S "$here" -B "$work/build" -DCMAKE_BUILD_TYPE=Release >/dev/null
cmake --build "$work/build" >/dev/null
recorder=$work/build/host_golden_recorder

out=${HOST_GOLDEN_OUT:-$golden/expected}
mkdir -p "$out" "$work/tmp"
if [ "$#" -gt 0 ]; then
    names=("$@")
else
    names=()
    for f in "$golden"/scenarios/*.json; do names+=("$(basename "$f" .json)"); done
fi
failed=0
for name in "${names[@]}"; do
    if ! TMPDIR=$work/tmp "$tmo" 120 "$recorder" scenario "$golden/scenarios/$name.json" "$out/$name.json"; then
        echo "FAILED: $name" >&2
        failed=1
    fi
done
echo "recorded ${#names[@]} scenarios"
exit $failed
