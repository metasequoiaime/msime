#!/usr/bin/env bash
# WP0-D on Windows without a Windows machine: run the Go round trip, cross-compiled with GOOS=windows GOARCH=amd64 CGO_ENABLED=0, against the x86_64-pc-windows-gnu spike DLL under Wine in a linux/amd64 container (emulated on an arm64 host). Wine is not Windows: a pass here shows the loader resolves both symbol sets to one module under Wine's PE loader, not that Windows' does.
#
#   rbuild bash crates/spike-dual-export/scripts/windows-in-wine.sh <wine-image>
#
# Expects target/x86_64-pc-windows-gnu/debug/spike_dual_export.dll, target/wp0d/roundtrip-windows-amd64.exe and the fixture linux-in-docker.sh leaves in target/wp0d/fixture.
set -euo pipefail
image=${1:?usage: windows-in-wine.sh <wine-image>}
repo_root=$(cd "$(dirname "$0")/../../.." && pwd)
cd "$repo_root"
docker run --rm --init --platform linux/amd64 -v "$repo_root":/source:ro "$image" bash -euo pipefail -c '
  echo "== environment"
  uname -srm
  wine --version
  wine "Z:\\source\\target\\wp0d\\roundtrip-windows-amd64.exe" \
    -lib "Z:\\source\\target\\x86_64-pc-windows-gnu\\debug\\spike_dual_export.dll" \
    -prebuilt "Z:\\source\\target\\wp0d\\fixture"
'
