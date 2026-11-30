#!/bin/sh
# Latency run for the core-ipc/v1 spike: builds ipc-server and ipc_client, then times IPC_ITERATIONS (default 100000) echo round trips at 256 B, 4 KiB and 64 KiB request frames, first with the machine as it is, then while the loadgen test runs with -test.cpu=4. Prints the environment and one JSON line per run to stdout. Everything it starts is killed and its scratch directory removed on exit.
# Usage: sh run.sh
set -eu
here=$(cd "$(dirname "$0")" && pwd)
iterations=${IPC_ITERATIONS:-100000}
work=$(mktemp -d)
server_pid=""
load_pid=""
cleanup() {
	if [ -n "$load_pid" ]; then kill "$load_pid" 2>/dev/null || true; fi
	if [ -n "$server_pid" ]; then kill "$server_pid" 2>/dev/null || true; fi
	wait 2>/dev/null || true
	rm -rf "$work"
}
trap cleanup EXIT INT TERM
cd "$here"

echo "# uname: $(uname -a)"
echo "# go: $(go version)"
echo "# cxx: $(${CXX:-c++} --version | head -1)"
if command -v nproc >/dev/null 2>&1; then echo "# cpus: $(nproc)"; else echo "# cpus: $(sysctl -n hw.ncpu)"; fi
echo "# iterations: $iterations"

CGO_ENABLED=0 go build -o "$work/ipc-server" ./cmd/ipc-server
${CXX:-c++} -std=c++17 -O2 -o "$work/ipc_client" client/ipc_client.cpp
# Built ahead so its compile time is not part of the load window; running the test binary with -test.cpu 4 is what go test -cpu=4 does after compiling.
CGO_ENABLED=0 go test -c -o "$work/loadgen.test" ./loadgen

sock="$work/run/core.sock"
echo "# socket: $sock (${#sock} bytes)"
timeout 1800 "$work/ipc-server" -endpoint "$sock" >"$work/server.out" 2>"$work/server.err" &
server_pid=$!
tries=0
until grep -q '^ready$' "$work/server.out" 2>/dev/null; do
	tries=$((tries + 1))
	if [ "$tries" -gt 100 ]; then
		echo "server did not start:" >&2
		cat "$work/server.err" >&2
		exit 1
	fi
	sleep 0.05
done

measure() {
	for size in 256 4096 65536; do
		"$work/ipc_client" --endpoint "$sock" --size "$size" --iterations "$iterations" --warmup 1000 --label "$1"
	done
}

echo "# idle: $(uptime)"
measure idle

IPC_LOAD_SECONDS=600 timeout 660 "$work/loadgen.test" -test.run TestCPULoad -test.cpu 4 -test.v >"$work/load.out" 2>&1 &
load_pid=$!
sleep 2
echo "# load: $(uptime)"
measure load
echo "# load end: $(uptime)"
