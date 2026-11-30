#!/bin/bash
# 收尾 `go tool nsgo build -target macos_arm64` 生成的 macOS 应用：把 Rust 宿主库和可选的 msime-mcp 放入 bundle，并重新签名整个 bundle。
#
#   packaging/macos/bundle.sh <App.app> <libmsime_host_api.dylib> [msime-mcp]
#
# nsgo 已经对应用执行 ad hoc 签名（cmd/nsgo/build.go 的 codesign --force --sign - <app>），之后再加入文件会破坏签名，因此这里先签新增内容，再从内向外重新签应用。MSIME_CODESIGN_IDENTITY 选择签名身份，默认值为 "-"。正式身份会启用 hardened runtime 并加时间戳，应用 entitlement 没有 com.apple.security.cs.disable-library-validation，所以库必须与应用使用同一 Team ID，本脚本用同一身份签两者来保证这一点。
#
# 库放在 Contents/Frameworks/libmsime_host_api.dylib，应用在没有 MSIME_HOST_LIBRARY 时从这里加载（internal/hostenv）；msime-mcp 放在 Contents/MacOS 的应用可执行文件旁，msime_client_mcp_status 会从这里查找。
set -euo pipefail

usage() {
  echo "usage: $0 <App.app> <libmsime_host_api.dylib> [msime-mcp]" >&2
  exit 2
}

[ "$#" -ge 2 ] && [ "$#" -le 3 ] || usage
app=${1%/}
library=$2
mcp=${3:-}
identity=${MSIME_CODESIGN_IDENTITY:--}

[ -d "$app/Contents/MacOS" ] && [ -f "$app/Contents/Info.plist" ] || { echo "$app is not an app bundle" >&2; exit 1; }
[ -f "$library" ] || { echo "$library is not a file" >&2; exit 1; }
[ -z "$mcp" ] || [ -f "$mcp" ] || { echo "$mcp is not a file" >&2; exit 1; }
file -b "$library" | grep -q 'Mach-O.*dynamically linked shared library' || { echo "$library is not a Mach-O dynamic library" >&2; exit 1; }
[ -z "$mcp" ] || file -b "$mcp" | grep -q 'Mach-O.*executable' || { echo "$mcp is not a Mach-O executable" >&2; exit 1; }

sign_args=(--force --sign "$identity")
if [ "$identity" != "-" ]; then
  sign_args+=(--options runtime --timestamp)
fi

frameworks="$app/Contents/Frameworks"
mkdir -p "$frameworks"
# Copy the bytes, not a link: a symbolic link out of the bundle would load a library the signature does not cover.
rm -f "$frameworks/libmsime_host_api.dylib"
cp "$library" "$frameworks/libmsime_host_api.dylib"
chmod 755 "$frameworks/libmsime_host_api.dylib"
codesign "${sign_args[@]}" "$frameworks/libmsime_host_api.dylib"

if [ -n "$mcp" ]; then
  rm -f "$app/Contents/MacOS/msime-mcp"
  cp "$mcp" "$app/Contents/MacOS/msime-mcp"
  chmod 755 "$app/Contents/MacOS/msime-mcp"
  codesign "${sign_args[@]}" "$app/Contents/MacOS/msime-mcp"
fi

# Libraries nsgo itself bundled were signed ad hoc; a release identity signs them again so every library in the app carries its Team ID.
if [ "$identity" != "-" ]; then
  for nested in "$frameworks"/*.dylib; do
    [ "$nested" = "$frameworks/libmsime_host_api.dylib" ] || codesign "${sign_args[@]}" "$nested"
  done
fi

# Keep what nsgo signed the app with (entitlements, requirements, flags, runtime version), only under the new seal.
codesign "${sign_args[@]}" --preserve-metadata=entitlements,requirements,flags,runtime "$app"
codesign --verify --deep --strict "$app"
