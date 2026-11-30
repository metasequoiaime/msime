#!/bin/sh
# Linux runs of the Go core's tests and of the Rust oracles they compare against, in Docker on the Mac Studio. rbuild only reaches the Studio's macOS, and Docker there (OrbStack) is a Linux VM, not a real Linux machine (docs/measurements/2026-11-go-core-p0/dual-export.md); a run on a real Linux machine stays a separate follow-up.
#
# Usage, from the repository root of a work tree:
#
#   rbuild sh scripts/go-core-linux-docker.sh [--oracle NAME]... [--root] -- <command...>
#   rbuild sh scripts/go-core-linux-docker.sh --clean
#
# Oracles, built in the Linux build-gate image (platforms/linux/tests/tools/Dockerfile.build-gate, reused or built through platforms/linux/scripts/package-image.py as platforms/linux/package-container.sh does) with CARGO_TARGET_DIR=target/linux-docker, so the macOS target/ of the mirror is untouched, and copied to target/linux-docker/oracles/<name>/:
#
#   host-bridge        cargo build -p msime-host-bridge --features dispatch-test  -> MSIME_HOST_BRIDGE
#   host-bridge-plain  cargo build -p msime-host-bridge                           -> MSIME_HOST_BRIDGE_PLAIN
#   lock-peer          cargo build -p msime-client-base --example lock_peer       -> MSIME_LOCK_PEER
#   host-api-lib       cargo build -p msime-host-api --features dispatch-test     -> MSIME_HOST_LIBRARY (libmsime_host_api.so)
#   engine-capi        cargo build -p msime-engine-capi                           -> MSIME_ENGINE_LIB (libmsime_engine_capi.so)
#
# The command then runs in golang:1.27.4-bookworm (golang:1.27.4-trixie when that tag does not exist), plus the one runtime library the oracles need that it lacks (run_image below), with the tree at /src as the working directory, CGO_ENABLED=1 (the race detector needs cgo on Linux), GOTOOLCHAIN=go1.27.4 (the image's own Go, nothing is downloaded), GOCACHE and GOMODCACHE in named volumes, and the variables above set to the oracles' absolute paths inside the container. It runs as the invoking Studio user's uid and gid, because tests check owner-only modes and wrong-owner refusals; --root runs it as root instead, with caches of its own (a module cache written by root is read-only to everyone else).
#
# Several work trees run this script at once on one Docker daemon, so every Docker command, --clean included, runs under one Studio-wide lock: the directory ${XDG_CACHE_HOME:-$HOME/.cache}/msime-go-core-linux-docker.lock, made with mkdir (atomic) and holding the holder's pid, process start time, mirror path and start date. A run waits for a held lock for at most three hours, naming the holder once a minute, and breaks it only when the recorded process no longer runs (same pid and same start time). The lock is released on EXIT, INT and TERM.
#
# Images and volumes are shared by every run from every work tree. A normal run never removes any. It pulls an image only when it is absent, and records in msime-go-core-linux-docker.state beside the lock each image it pulled or built; the volumes it creates carry the label msime.go-core-linux-docker=1. --clean (under the lock, without a command) removes only volumes with that label and images the state file records, nothing else.
#
# Exits with the command's status, 2 for a usage error, and otherwise with the status of the step that failed (an image build, an oracle build, the library check) or 1. Prints the images' digests, uname -srm and go version of the container.

set -eu
# pipefail where the shell has it (bash, and dash and macOS sh in their current versions).
# shellcheck disable=SC3040
if (set -o pipefail) 2>/dev/null; then
  set -o pipefail
fi

usage() {
  echo "usage: sh scripts/go-core-linux-docker.sh [--oracle host-bridge|host-bridge-plain|lock-peer|host-api-lib|engine-capi]... [--root] -- <command...>" >&2
  echo "       sh scripts/go-core-linux-docker.sh --clean" >&2
  exit 2
}

oracles=""
as_root=0
clean=0
while [ $# -gt 0 ]; do
  case $1 in
    --oracle)
      [ $# -ge 2 ] || usage
      case $2 in
        host-bridge | host-bridge-plain | lock-peer | host-api-lib | engine-capi) ;;
        *) echo "go-core-linux-docker: unknown oracle '$2'" >&2; usage ;;
      esac
      case " $oracles " in
        *" $2 "*) ;;
        *) oracles="$oracles $2" ;;
      esac
      shift 2
      ;;
    --root) as_root=1; shift ;;
    --clean) clean=1; shift ;;
    --) shift; break ;;
    *) echo "go-core-linux-docker: unexpected argument '$1'" >&2; usage ;;
  esac
done
if [ "$clean" = 1 ]; then
  if [ $# -gt 0 ] || [ -n "$oracles" ] || [ "$as_root" = 1 ]; then
    echo "go-core-linux-docker: --clean takes no command, oracle or --root" >&2
    usage
  fi
elif [ $# -eq 0 ]; then
  usage
fi

repo_root=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo_root"

cache_dir=${XDG_CACHE_HOME:-$HOME/.cache}
lock_dir=$cache_dir/msime-go-core-linux-docker.lock
break_dir=$cache_dir/msime-go-core-linux-docker.lock.break
state_file=$cache_dir/msime-go-core-linux-docker.state
volume_label=msime.go-core-linux-docker=1
lock_wait_limit=10800

# Unique per run: the mirror (its path's checksum) and this process.
mirror_hash=$(printf '%s' "$repo_root" | cksum | cut -d ' ' -f 1)
run_id=$mirror_hash-$$

lock_held=0
container=""
scratch=""

# shellcheck disable=SC2329
on_exit() {
  status=$?
  trap - EXIT INT TERM
  if [ -n "$container" ]; then
    docker rm -f "$container" >/dev/null 2>&1 || true
  fi
  if [ -n "$scratch" ]; then
    rm -rf "$scratch"
  fi
  if [ "$lock_held" = 1 ]; then
    rm -rf "$lock_dir"
  fi
  exit "$status"
}
trap on_exit EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- lock ----

process_start() {
  ps -o lstart= -p "$1" 2>/dev/null || true
}

holder_field() {
  sed -n "s/^$1=//p" "$lock_dir/holder" 2>/dev/null || true
}

# True when the lock's recorded holder is gone: its pid runs no more, or runs a different process (another start time). A lock without a holder file yet is gone only once it is more than a minute old, since its maker writes the file right after mkdir.
holder_gone() {
  gone_pid=$(holder_field pid)
  if [ -z "$gone_pid" ]; then
    [ -d "$lock_dir" ] && [ -n "$(find "$lock_dir" -maxdepth 0 -mmin +1 2>/dev/null)" ]
    return
  fi
  [ "$(process_start "$gone_pid")" != "$(holder_field started_process)" ]
}

# Breaks a stale lock. Only one waiter breaks at a time (the break directory), and it checks again under that, so a waiter can never remove a lock another waiter has just taken.
break_stale_lock() {
  if ! mkdir "$break_dir" 2>/dev/null; then
    if [ -n "$(find "$break_dir" -maxdepth 0 -mmin +1 2>/dev/null)" ]; then
      rm -rf "$break_dir"
    fi
    return 0
  fi
  if holder_gone; then
    echo "go-core-linux-docker: breaking a stale lock: $(tr '\n' ' ' <"$lock_dir/holder" 2>/dev/null || echo 'no holder recorded')" >&2
    rm -rf "$lock_dir"
  fi
  rmdir "$break_dir"
}

acquire_lock() {
  mkdir -p "$cache_dir"
  wait_start=$(date +%s)
  next_report=$wait_start
  while ! mkdir "$lock_dir" 2>/dev/null; do
    if holder_gone; then
      break_stale_lock
      continue
    fi
    now=$(date +%s)
    if [ $((now - wait_start)) -ge "$lock_wait_limit" ]; then
      echo "go-core-linux-docker: gave up after waiting $((now - wait_start)) s for $lock_dir, held by: $(tr '\n' ' ' <"$lock_dir/holder" 2>/dev/null)" >&2
      exit 1
    fi
    if [ "$now" -ge "$next_report" ]; then
      echo "go-core-linux-docker: waiting for $lock_dir ($((now - wait_start)) s), held by: $(tr '\n' ' ' <"$lock_dir/holder" 2>/dev/null)" >&2
      next_report=$((now + 60))
    fi
    sleep 2
  done
  lock_held=1
  {
    echo "pid=$$"
    echo "started_process=$(process_start $$)"
    echo "mirror=$repo_root"
    echo "started=$(date '+%Y-%m-%dT%H:%M:%S%z')"
  } >"$lock_dir/holder.tmp"
  mv "$lock_dir/holder.tmp" "$lock_dir/holder"
  waited=$(($(date +%s) - wait_start))
  echo "go-core-linux-docker: lock taken after ${waited} s" >&2
}

# ---- shared images and volumes ----

record_image() {
  if ! grep -qxF "image $1" "$state_file" 2>/dev/null; then
    echo "image $1" >>"$state_file"
  fi
}

ensure_volume() {
  if ! docker volume inspect "$1" >/dev/null 2>&1; then
    docker volume create --label "$volume_label" "$1" >/dev/null
  fi
}

clean() {
  for v in $(docker volume ls -q --filter "label=$volume_label"); do
    if docker volume rm "$v" >/dev/null; then
      echo "go-core-linux-docker: removed volume $v" >&2
    fi
  done
  if [ -f "$state_file" ]; then
    kept=""
    while read -r kind ref; do
      [ "$kind" = image ] || continue
      if ! docker image inspect "$ref" >/dev/null 2>&1 </dev/null; then
        continue
      fi
      if docker image rm "$ref" >/dev/null </dev/null; then
        echo "go-core-linux-docker: removed image $ref" >&2
      else
        kept="$kept$kind $ref
"
      fi
    done <"$state_file"
    if [ -n "$kept" ]; then
      printf '%s' "$kept" >"$state_file"
    else
      rm -f "$state_file"
    fi
  fi
}

go_image() {
  for candidate in golang:1.27.4-bookworm golang:1.27.4-trixie; do
    if docker image inspect "$candidate" >/dev/null 2>&1; then
      echo "$candidate"
      return 0
    fi
    if docker pull -q "$candidate" >&2; then
      record_image "$candidate"
      echo "$candidate"
      return 0
    fi
    echo "go-core-linux-docker: could not pull $candidate" >&2
  done
  return 1
}

# The oracles are built in the build-gate image and link its shared libraries; of those, golang:1.27.4-bookworm lacks only libasound2 (host-bridge links it through msime-settings-host and its audio dependencies). So the command runs in the Go image plus that runtime library, a local image built from stdin with an empty context and tagged by the recipe and the Go image's ID, so a new Go image or recipe gets a new tag and an existing one is reused.
run_image() {
  base_id=$(docker image inspect --format '{{.Id}}' "$1")
  recipe="FROM $1
RUN apt-get update && apt-get install -y --no-install-recommends libasound2 && rm -rf /var/lib/apt/lists/*"
  key=$(printf '%s\n%s\n' "$recipe" "$base_id" | cksum | cut -d ' ' -f 1)
  tag=msime-go-core-linux-go:$key
  if ! docker image inspect "$tag" >/dev/null 2>&1; then
    echo "go-core-linux-docker: building $tag" >&2
    printf '%s\n' "$recipe" | docker build -q -t "$tag" - >&2
    record_image "$tag"
  fi
  echo "$tag"
}

# Fails when an oracle needs a shared library the image the command runs in does not have, which would otherwise surface as exit status 127 deep inside a test.
check_oracle_libraries() {
  check_image=$1
  shift
  container=msime-go-core-linux-$run_id-ldd
  # shellcheck disable=SC2016
  docker run --rm --name "$container" -v "$repo_root":/src:ro -w /src "$check_image" sh -c '
    status=0
    for f in "$@"; do
      if ! libraries=$(ldd "$f" 2>&1); then
        echo "go-core-linux-docker: ldd $f failed: $libraries" >&2
        status=1
        continue
      fi
      missing=$(echo "$libraries" | grep "not found" || true)
      if [ -n "$missing" ]; then
        echo "go-core-linux-docker: $f needs libraries the Go image lacks:" >&2
        echo "$missing" >&2
        status=1
      fi
    done
    exit $status' sh "$@"
  container=""
}

# Runs in a command substitution, so the scratch directory comes from the caller, whose EXIT trap removes it.
build_gate_image() {
  if ! python3 platforms/linux/scripts/package-image.py msime-linux-build-gate platforms/linux/tests/tools/Dockerfile.build-gate >"$scratch/id" 2>"$scratch/log"; then
    cat "$scratch/log" >&2
    return 1
  fi
  cat "$scratch/log" >&2
  built=$(sed -n 's/^build package image: //p' "$scratch/log")
  if [ -n "$built" ]; then
    record_image "$built"
  fi
  cat "$scratch/id"
}

# ---- oracles ----

oracle_cargo_args() {
  case $1 in
    host-bridge) echo "-p msime-host-bridge --features dispatch-test" ;;
    host-bridge-plain) echo "-p msime-host-bridge" ;;
    lock-peer) echo "-p msime-client-base --example lock_peer" ;;
    host-api-lib) echo "-p msime-host-api --features dispatch-test" ;;
    engine-capi) echo "-p msime-engine-capi" ;;
  esac
}

oracle_artifact() {
  case $1 in
    host-bridge | host-bridge-plain) echo "debug/msime-host-bridge" ;;
    lock-peer) echo "debug/examples/lock_peer" ;;
    host-api-lib) echo "debug/libmsime_host_api.so" ;;
    engine-capi) echo "debug/libmsime_engine_capi.so" ;;
  esac
}

oracle_env() {
  case $1 in
    host-bridge) echo MSIME_HOST_BRIDGE ;;
    host-bridge-plain) echo MSIME_HOST_BRIDGE_PLAIN ;;
    lock-peer) echo MSIME_LOCK_PEER ;;
    host-api-lib) echo MSIME_HOST_LIBRARY ;;
    engine-capi) echo MSIME_ENGINE_LIB ;;
  esac
}

# host-bridge and host-bridge-plain write the same file, so each oracle is copied out of the shared target directory right after its build.
build_oracles() {
  gate=$1
  ensure_volume msime-go-core-linux-docker-cargo-registry
  ensure_volume msime-go-core-linux-docker-cargo-git
  for oracle in $oracles; do
    artifact=$(oracle_artifact "$oracle")
    echo "go-core-linux-docker: building oracle $oracle (cargo build $(oracle_cargo_args "$oracle"))" >&2
    container=msime-go-core-linux-$run_id-$oracle
    # shellcheck disable=SC2046
    docker run --rm --init --name "$container" \
      -v "$repo_root":/src -w /src \
      -v msime-go-core-linux-docker-cargo-registry:/usr/local/cargo/registry \
      -v msime-go-core-linux-docker-cargo-git:/usr/local/cargo/git \
      -e CARGO_TARGET_DIR=/src/target/linux-docker \
      ${CARGO_BUILD_JOBS:+-e CARGO_BUILD_JOBS="$CARGO_BUILD_JOBS"} \
      "$gate" sh -euc 'o=$1 a=$2; shift 2; cargo build "$@"; mkdir -p "target/linux-docker/oracles/$o"; cp "target/linux-docker/$a" "target/linux-docker/oracles/$o/"' \
      sh "$oracle" "$artifact" $(oracle_cargo_args "$oracle") >&2
    container=""
  done
}

# ---- main ----

acquire_lock

if [ "$clean" = 1 ]; then
  clean
  exit 0
fi

image=$(go_image)
case $image in
  *-trixie) echo "go-core-linux-docker: golang:1.27.4-bookworm does not exist; using $image" >&2 ;;
esac
echo "go-core-linux-docker: go image $image $(docker image inspect --format '{{join .RepoDigests " "}} {{.Id}}' "$image")" >&2
base_image=$image
image=$(run_image "$base_image")
echo "go-core-linux-docker: run image $image $(docker image inspect --format '{{.Id}}' "$image")" >&2

oracle_env_args=""
if [ -n "$oracles" ]; then
  scratch=$(mktemp -d "${TMPDIR:-/tmp}/go-core-linux-docker.XXXXXX")
  gate=$(build_gate_image)
  echo "go-core-linux-docker: build-gate image $gate" >&2
  build_oracles "$gate"
  oracle_files=""
  for oracle in $oracles; do
    oracle_file=target/linux-docker/oracles/$oracle/$(basename "$(oracle_artifact "$oracle")")
    oracle_files="$oracle_files $oracle_file"
    oracle_env_args="$oracle_env_args -e $(oracle_env "$oracle")=/src/$oracle_file"
  done
  # shellcheck disable=SC2086
  check_oracle_libraries "$image" $oracle_files
fi

if [ "$as_root" = 1 ]; then
  cache_suffix=root
  user=0:0
else
  cache_suffix=u$(id -u)
  user=$(id -u):$(id -g)
fi
gocache=msime-go-core-linux-docker-gocache-$cache_suffix
gomodcache=msime-go-core-linux-docker-gomodcache-$cache_suffix
ensure_volume "$gocache"
ensure_volume "$gomodcache"
if [ "$as_root" = 0 ]; then
  # A new named volume's root is owned by root; hand the two cache roots to the user the command runs as (their contents are already the user's).
  container=msime-go-core-linux-$run_id-chown
  docker run --rm --name "$container" --user 0:0 \
    -v "$gocache":/caches/build -v "$gomodcache":/caches/mod \
    "$base_image" chown "$user" /caches/build /caches/mod
  container=""
fi

container=msime-go-core-linux-$run_id
set +e
# shellcheck disable=SC2086
docker run --rm --init --name "$container" --user "$user" \
  -v "$repo_root":/src -w /src \
  -v "$gocache":/caches/build -v "$gomodcache":/caches/mod \
  -e GOCACHE=/caches/build -e GOMODCACHE=/caches/mod \
  -e CGO_ENABLED=1 -e GOTOOLCHAIN=go1.27.4 -e HOME=/tmp/home \
  $oracle_env_args \
  "$image" sh -c 'mkdir -p "$HOME" && echo "go-core-linux-docker: $(uname -srm), $(go version), uid $(id -u)" >&2 && exec "$@"' sh "$@"
status=$?
set -e
container=""
echo "go-core-linux-docker: command exited $status" >&2
exit "$status"
