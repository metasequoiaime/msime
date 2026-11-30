#!/usr/bin/env bash
# WP0-D on Linux: build the spike in a Linux container (a Linux VM under Docker Desktop on macOS, not a Linux machine), list what the .so exports and what the .a defines, run the Go round trip, and leave a prebuilt fixture for the Wine run.
#
#   rbuild bash crates/spike-dual-export/scripts/linux-in-docker.sh <image>
#
# <image> is an existing rust:1.97.1-bookworm based image with python3 (the repository's msime-linux-build-gate). The Go round trip must already sit at target/wp0d/roundtrip-linux-<arch>, cross-compiled with GOOS=linux CGO_ENABLED=0. Everything is written under target/wp0d.
set -euo pipefail
image=${1:?usage: linux-in-docker.sh <image>}
repo_root=$(cd "$(dirname "$0")/../../.." && pwd)
cd "$repo_root"
mkdir -p target/wp0d
docker run --rm --init \
  -v "$repo_root":/source -w /source \
  -e CARGO_TARGET_DIR=/source/target/wp0d/linux \
  -e CARGO_HOME=/source/target/wp0d/cargo-home \
  "$image" bash -euo pipefail -c '
    echo "== environment"
    uname -srm
    head -1 /etc/os-release
    rustc --version
    nm --version | head -1
    cargo build -p spike-dual-export --locked
    out=/source/target/wp0d/linux/debug
    grep -o "msime_engine_[a-z_0-9]*(" crates/engine-capi/include/msime_engine.h | tr -d "(" | sort -u > /tmp/header.txt
    echo "== header functions: $(wc -l < /tmp/header.txt)"
    echo "== nm -D --defined-only libspike_dual_export.so (T symbols named msime_*)"
    nm -D --defined-only "$out/libspike_dual_export.so" | awk "\$2==\"T\" && \$3 ~ /^msime_/ {print \$3}" | sort > /tmp/so.txt
    cat /tmp/so.txt
    echo "msime_engine_ exported: $(grep -c ^msime_engine_ /tmp/so.txt)"
    grep ^msime_engine_ /tmp/so.txt | diff /tmp/header.txt - && echo "so exports match the header"
    echo "== nm --defined-only libspike_dual_export.a (global T symbols named msime_*)"
    nm --defined-only "$out/libspike_dual_export.a" 2>/dev/null | awk "\$2==\"T\" && \$3 ~ /^msime_/ {print \$3}" | sort > /tmp/a.txt
    echo "msime_engine_ defined: $(grep -c ^msime_engine_ /tmp/a.txt), msime_client_ defined: $(grep -c ^msime_client_ /tmp/a.txt)"
    grep ^msime_engine_ /tmp/a.txt | diff /tmp/header.txt - && echo "a defines match the header"
    echo "== Go round trip"
    "/source/target/wp0d/roundtrip-linux-$(uname -m | sed s/x86_64/amd64/\;s/aarch64/arm64/)" -lib "$out/libspike_dual_export.so" -fixture /source/crates/engine-capi/tests/fixture/make_fixture.py
    rm -rf /source/target/wp0d/fixture
    python3 crates/engine-capi/tests/fixture/make_fixture.py /source/target/wp0d/fixture
  '
