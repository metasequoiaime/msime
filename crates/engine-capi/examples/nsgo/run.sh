#!/usr/bin/env bash
# This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.
#
# Runs the example window on the fixture dictionary: builds ../../tests/fixture into a temporary directory, points MSIME_ENGINE_RESOURCES at it and MSIME_ENGINE_LIB at the engine library, and starts the app with go tool nsgo dev. The app keeps user_data and cache in a temporary directory of its own under the same one, and everything goes when the app or this script ends.
#
#   run.sh
#
# MSIME_ENGINE_LIB defaults to this checkout's target/debug library, built from the repository root with `CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi` (Xcode 27's dyld refuses the dylib a stripping dev build makes; see ../../go/README.md).
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../../.." && pwd)
case "$(uname -s)" in
  Darwin) library=libmsime_engine_capi.dylib ;;
  *) library=libmsime_engine_capi.so ;;
esac
export MSIME_ENGINE_LIB=${MSIME_ENGINE_LIB:-$repo/target/debug/$library}
if [ ! -f "$MSIME_ENGINE_LIB" ]; then
  echo "run.sh: no engine library at $MSIME_ENGINE_LIB; build it with CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi or set MSIME_ENGINE_LIB" >&2
  exit 1
fi

root=$(mktemp -d "${TMPDIR:-/tmp}/msime-engine-nsgo.XXXXXX")
trap 'rm -rf "$root"' EXIT
python3 "$here/../../tests/fixture/make_fixture.py" "$root/resources"
export MSIME_ENGINE_RESOURCES=$root/resources
# The app makes its user_data and cache directory with os.MkdirTemp, so it lands in root and goes with it even if the app is killed.
export TMPDIR=$root
export CGO_ENABLED=0

cd "$here"
go tool nsgo dev
