#!/bin/sh
# Builds cmd/tmpdir-probe into a background-only .app in a scratch directory, launches it twice through LaunchServices (open -n -W), prints both reports next to the shell's own $TMPDIR and getconf DARWIN_USER_TEMP_DIR, then unregisters and deletes the bundle.
# Usage: sh probe-macos.sh
set -eu
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
app="$work/MSIMESpikeTmpdirProbe.app"
lsregister=/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister
cleanup() {
	if [ -d "$app" ]; then "$lsregister" -u "$app" 2>/dev/null || true; fi
	rm -rf "$work"
}
trap cleanup EXIT INT TERM

mkdir -p "$app/Contents/MacOS"
(cd "$here" && CGO_ENABLED=0 GOOS=darwin go build -o "$app/Contents/MacOS/tmpdir-probe" ./cmd/tmpdir-probe)
cat >"$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>dev.msime-spike.tmpdir-probe</string>
<key>CFBundleExecutable</key><string>tmpdir-probe</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleName</key><string>MSIMESpikeTmpdirProbe</string>
<key>LSBackgroundOnly</key><true/>
</dict></plist>
PLIST
codesign --force --sign - "$app" >/dev/null 2>&1

echo "# shell TMPDIR: $TMPDIR"
echo "# getconf DARWIN_USER_TEMP_DIR: $(getconf DARWIN_USER_TEMP_DIR)"
for n in 1 2; do
	# open -W cannot always block on an app that exits this quickly ("Unable to block on application"), so wait for the report file as well.
	timeout 60 open -n -W "$app" --args "$work/launch$n.json" || true
	tries=0
	until [ -s "$work/launch$n.json" ]; do
		tries=$((tries + 1))
		if [ "$tries" -gt 200 ]; then
			echo "launch $n wrote no report" >&2
			exit 1
		fi
		sleep 0.05
	done
	echo "# launch $n"
	cat "$work/launch$n.json"
done
