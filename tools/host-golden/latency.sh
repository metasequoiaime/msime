#!/usr/bin/env bash
# Host-level latency baseline over the latency-3 corpus through today's msime_client_*. Usage, from the repository root: tools/host-golden/latency.sh <verified-resources> > tools/host-golden/latency-baseline.txt
# The resources are copied into a mktemp -d first, so the source directory is only read; msime_client_prepare_host verifies the copy against the pinned desktop lock before any keystroke is timed. Everything temporary is removed on exit.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
source_resources=${1:?usage: latency.sh <verified-resources>}
set_file=$repo/resources/eval/sentences-nine-key-v1.tsv
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tmo=$(command -v timeout || command -v gtimeout)

cargo build --release --locked -p msime-host-api --manifest-path "$repo/Cargo.toml" >&2
cmake -S "$here" -B "$work/build" -DCMAKE_BUILD_TYPE=Release >/dev/null
cmake --build "$work/build" >/dev/null
cp -R "$source_resources" "$work/resources"
mkdir -p "$work/state"

echo "host-level latency baseline (design 2026-11-15-nsgo-go-core.md section 7 item 10), recorded before P1 through today's msime_client_*"
echo "command: tools/host-golden/latency.sh <verified-resources>  (recorder: host_golden_recorder latency <copy> <state> resources/eval/sentences-nine-key-v1.tsv --warmup 5)"
echo "commit: $(git -C "$repo" rev-parse HEAD 2>/dev/null || echo unknown)$(git -C "$repo" diff --quiet HEAD -- crates 2>/dev/null || echo ' (crates/ has uncommitted changes)')"
echo "library: libmsime_host_api, cargo build --release --locked -p msime-host-api, default features (no onnx-rerank: the keyboard model is the bundled sentence-model.safetensors, the model latency-3 measured)"
echo "resource lock: resources/desktop-dictionary.lock.json source_commit=$(sed -n 's/.*"source_commit": *"\([0-9a-f]*\)".*/\1/p' "$repo/resources/desktop-dictionary.lock.json")"
echo "machine: $(sysctl -n hw.model 2>/dev/null || uname -m), $(sysctl -n machdep.cpu.brand_string 2>/dev/null || true), $(sw_vers -productName 2>/dev/null || uname -s) $(sw_vers -productVersion 2>/dev/null || uname -r)"
echo "load before: $(uptime | sed 's/.*load averages*: //')"
echo "rustc: $(rustc --version)"
echo "session: msime_client_prepare_host on the copied resources, then preferences scheme quanpin, default_ime_mode chinese, learning false; msime_client_set_key_grid(1) nine-key; cases alternate which arm types first; one msime_client_command(CANCEL) before each case"
echo
# 2>&1: the library reports through stderr ("msime: keyboard reranker ...") whether the keyboard model was attached and why, which says what the "on" arm measured; the temporary path is replaced (pipefail keeps the recorder's exit code).
"$tmo" 600 "$work/build/host_golden_recorder" latency "$work/resources" "$work/state" "$set_file" --warmup 5 2>&1 | sed -E "s|/[^ ]*/resources/|<copied-resources>/|g"
echo
echo "load after: $(uptime | sed 's/.*load averages*: //')"
