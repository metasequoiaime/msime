#!/usr/bin/env bash
# Builds the NSGo settings as the static XCFramework MSIMEApp links (nsgo build -embed -target ios) and stages it where platforms/ios/App/NSGoSettings.xcconfig looks for it: apps/settings-nsgo/out/ios/msimesettingsnsgo.xcframework, out/ios/msime-settings-nsgoResources and out/ios/nsgo.xcconfig, the settings that put the module on MSIMEApp's Swift include path, link its slice for the SDK being built and name the resources. Without this staging MSIMEApp builds without the NSGo settings.
#
# It runs on a Mac with Go and Xcode (the Studio has no Go); rbuild mirrors out/ to the Studio, where the Xcode build of platforms/ios picks it up. The Go archive must only reference msime_client_call and msime_client_string_free: MSIMEApp's libmsime_host_api.a defines them, so the app links one copy of the Rust core, and a definition in the archive fails the build here.
set -euo pipefail

app_dir=$(cd "$(dirname "$0")/../.." && pwd)
cd "$app_dir"
export GOTOOLCHAIN=${GOTOOLCHAIN:-go1.27.4}

name=$(awk '/^name:/{print $2; exit}' nsgo.yaml)
version=$(awk '/^version:/{print $2; exit}' nsgo.yaml)
module=msimesettingsnsgo
built="out/$name-$version-ios"
staged=out/ios

go tool nsgo build -embed -target ios

framework="$built/$module.xcframework"
resources="$built/${name}Resources"
[ -d "$framework" ] || { echo "nsgo build left no $framework" >&2; exit 1; }
[ -d "$resources" ] || { echo "nsgo build left no $resources" >&2; exit 1; }

archives=0
for archive in "$framework"/*/"lib$module.a"; do
  [ -f "$archive" ] || continue
  archives=$((archives + 1))
  symbols=$(nm -g "$archive" 2>/dev/null)
  if grep -E ' [TDSBC] _msime_client_' <<< "$symbols" >/dev/null; then
    echo "$archive defines msime_client_* symbols; the Rust core must come from libmsime_host_api.a only" >&2
    grep -E ' [TDSBC] _msime_client_' <<< "$symbols" | sort -u >&2
    exit 1
  fi
  for symbol in _msime_client_call _msime_client_string_free; do
    grep -E " U $symbol\$" <<< "$symbols" >/dev/null || { echo "$archive does not reference $symbol" >&2; exit 1; }
  done
done
[ "$archives" -gt 0 ] || { echo "$framework holds no lib$module.a" >&2; exit 1; }

for slice in ios-arm64 ios-arm64_x86_64-simulator; do
  for file in "lib$module.a" Headers/module.modulemap; do
    [ -f "$framework/$slice/$file" ] || { echo "$framework has no $slice/$file" >&2; exit 1; }
  done
done

rm -rf "$staged"
mkdir -p "$staged"
mv "$framework" "$resources" "$staged/"
rmdir "$built"
# Paths from MSIMEApp's SRCROOT (platforms/ios). The xcconfig is the switch platforms/ios/App/NSGoSettings.xcconfig includes, so it is written last: a staging that failed halfway leaves the app building without the NSGo settings rather than linking half of them.
cat > "$staged/nsgo.xcconfig" <<XCCONFIG
// Written by apps/settings-nsgo/packaging/ios/build.sh; included by platforms/ios/App/NSGoSettings.xcconfig.
MSIME_NSGO_ROOT = \$(SRCROOT)/../../apps/settings-nsgo/$staged
MSIME_NSGO_SLICE[sdk=iphoneos*] = ios-arm64
MSIME_NSGO_SLICE[sdk=iphonesimulator*] = ios-arm64_x86_64-simulator
MSIME_NSGO_LIBRARY = \$(MSIME_NSGO_ROOT)/$module.xcframework/\$(MSIME_NSGO_SLICE)
SWIFT_INCLUDE_PATHS = \$(inherited) \$(MSIME_NSGO_LIBRARY)/Headers
OTHER_LDFLAGS = \$(inherited) \$(MSIME_NSGO_LIBRARY)/lib$module.a
MSIME_NSGO_RESOURCES = \$(MSIME_NSGO_ROOT)/${name}Resources
XCCONFIG
echo "staged $app_dir/$staged/$module.xcframework, $app_dir/$staged/${name}Resources and $app_dir/$staged/nsgo.xcconfig"
