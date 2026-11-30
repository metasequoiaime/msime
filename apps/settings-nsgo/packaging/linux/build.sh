#!/usr/bin/env bash
# 为 Linux 包构建 NSGo 设置应用，并放到 platforms/linux/package-container.sh 交给 CMake 的位置（MSIME_SETTINGS_NSGO_BINARY）。
#
#   apps/settings-nsgo/packaging/linux/build.sh [x86_64|aarch64]
#
# 默认架构取本机 uname -m，也就是包容器的架构。构建使用 `go tool nsgo build -target linux_x64|linux_arm64`，不使用裸 go build：nsgo 通过 -X 注入应用 id，否则 NSGo 数据目录会回退到 "default"。NSGo 在 Linux 上强制 CGO_ENABLED=0，因此只要有 Go 就能从任意主机交叉编译；模块要求 go 1.27.0，旧 Go 会由 GOTOOLCHAIN 自动获取。
#
# 输出为 apps/settings-nsgo/out/linux/msime-linux-settings-nsgo，并在 stdout 打印路径。包会把它安装在 msime-linux-desktop（GTK 低于 4.14 时回退到的 Tauri shell，见 internal/platform/preflight_desktoplinux.go）和 msime-mcp 旁边（MCP 页面从设置可执行文件旁查找），msime-linux-settings 启动器通过 MSIME_HOST_LIBRARY 指向包内的 libmsime_host_api.so。
set -euo pipefail

app=$(cd "$(dirname "$0")/../.." && pwd)
machine=${1:-$(uname -m)}
case "$machine" in
  x86_64 | amd64) target=linux_x64 ;;
  aarch64 | arm64) target=linux_arm64 ;;
  *)
    echo "no NSGo Linux target for $machine" >&2
    exit 2
    ;;
esac
command -v go >/dev/null 2>&1 || {
  echo "Go is required to build the NSGo settings app (the module asks for go 1.27.0, which GOTOOLCHAIN fetches)" >&2
  exit 2
}

cd "$app"
name=$(sed -n 's/^name: *//p' nsgo.yaml)
version=$(sed -n 's/^version: *//p' nsgo.yaml)
[ -n "$name" ] && [ -n "$version" ] || {
  echo "nsgo.yaml names no app or version" >&2
  exit 1
}
built="out/$name-$version-$target/$name"
rm -f "$built"
GOTOOLCHAIN="${GOTOOLCHAIN:-go1.27.4}" CGO_ENABLED=0 go tool nsgo build -target "$target" >&2
[ -f "$built" ] && [ -x "$built" ] || {
  echo "go tool nsgo build left no executable $built" >&2
  exit 1
}
mkdir -p out/linux
install -m 0755 "$built" out/linux/msime-linux-settings-nsgo
echo "$app/out/linux/msime-linux-settings-nsgo"
