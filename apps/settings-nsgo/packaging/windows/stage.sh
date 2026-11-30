#!/bin/bash
# 收尾 `go tool nsgo build -target windows_x64` 生成的 Windows 文件夹：把 Rust 宿主库和可选的 msime-mcp.exe 放到应用可执行文件旁，并附上在 Windows 机器上开关这个原型的脚本。
#
#   packaging/windows/stage.sh <out/msime-settings-nsgo-<version>-windows_x64> <msime_host_api.dll> [msime-mcp.exe]
#
# 应用在没有 MSIME_HOST_LIBRARY 时从自身目录加载 msime_host_api.dll（internal/hostenv）；msime_client_mcp_status 按 msime_client.h 的约定从进程可执行文件旁查找 msime-mcp.exe，也就是从这个应用旁查找。整个文件夹会复制到 Windows 机器上输入法 Server 目录之外的位置，安装器升级时会删除 Server 目录；其中的 Use-NSGoSettings.ps1 把 Server 指向应用（MSIME_CLIENT_SETTINGS_COMMAND），并复制安装的版本声明。
#
# Never build the app with a bare `go build`: nsgo links its metadata in with -X (the app id behind its data directory) and the GUI subsystem flag, which this script checks.
set -euo pipefail

usage() {
  echo "usage: $0 <nsgo windows_x64 build directory> <msime_host_api.dll> [msime-mcp.exe]" >&2
  exit 2
}

[ "$#" -ge 2 ] && [ "$#" -le 3 ] || usage
dir=${1%/}
library=$2
mcp=${3:-}
app=msime-settings-nsgo.exe
script_dir=$(cd "$(dirname "$0")" && pwd)

[ -d "$dir" ] || { echo "$dir is not a directory" >&2; exit 1; }
[ -f "$dir/$app" ] || { echo "$dir has no $app" >&2; exit 1; }
[ -f "$library" ] || { echo "$library is not a file" >&2; exit 1; }
[ -z "$mcp" ] || [ -f "$mcp" ] || { echo "$mcp is not a file" >&2; exit 1; }

# The Server starts the settings with CreateProcessW and expects a window, not a console: the app must be the x64 GUI binary nsgo links with -H=windowsgui. file(1) words its PE descriptions differently from version to version, so each property is checked on its own.
# pe <path> <kind>: kind is gui (an executable with a window), dll, or exe (any executable that is not a DLL).
pe() {
  local description
  description=$(file -b "$1")
  case "$description" in *PE32+*x86-64*) ;; *) return 1 ;; esac
  case "$2" in
    gui) [[ $description == *"(GUI)"* && $description != *"(DLL)"* ]] ;;
    dll) [[ $description == *"(DLL)"* ]] ;;
    exe) [[ $description != *"(DLL)"* ]] ;;
  esac
}
pe "$dir/$app" gui || { echo "$dir/$app is not an x64 Windows GUI executable" >&2; exit 1; }
pe "$library" dll || { echo "$library is not an x64 Windows DLL" >&2; exit 1; }
[ -z "$mcp" ] || pe "$mcp" exe || { echo "$mcp is not an x64 Windows executable" >&2; exit 1; }

# 应用绑定 host-api 和 Engine 符号（internal/rust/transport_purego.go），缺少这些符号的库只能在 Windows 机器上才会失败。两者都不能依赖 MinGW runtime DLL，因为应用旁不会安装这些 DLL；MinGW 构建的 msime-mcp.exe 会动态链接 libstdc++，所以不把它放进这里，由 Use-NSGoSettings.ps1 复制已安装的版本。
# `-p` prints the PE headers with the import and export tables; LLVM's objdump does that in a moment, while MinGW's walks the whole of a debug build first, so LLVM's is tried first.
objdump_tool=""
for tool in llvm-objdump objdump x86_64-w64-mingw32-objdump; do
  command -v "$tool" >/dev/null 2>&1 || continue
  # A host's own GNU objdump reads no PE files; LLVM's and MinGW's do.
  case "$tool" in
    x86_64-w64-mingw32-objdump) ;;
    *) "$tool" --version 2>/dev/null | grep -qi llvm || continue ;;
  esac
  objdump_tool=$tool
  break
done
if [ -n "$objdump_tool" ] && library_dump=$("$objdump_tool" -p "$library" 2>/dev/null); then
  for name in msime_client_abi_version msime_client_call msime_client_string_free msime_engine_abi_version; do
    grep -Eq "[[:space:]]${name}\$" <<<"$library_dump" || { echo "$library does not export $name" >&2; exit 1; }
  done
  mingw_runtime='DLL Name: *(libgcc_s_[a-z0-9_-]*|libwinpthread-1|libstdc\+\+-6)\.dll'
  if grep -Eiq "$mingw_runtime" <<<"$library_dump"; then
    echo "$library needs a MinGW runtime DLL, which is not installed beside the app" >&2
    exit 1
  fi
  if [ -n "$mcp" ]; then
    mcp_dump=$("$objdump_tool" -p "$mcp" 2>/dev/null) || { echo "$objdump_tool cannot read $mcp" >&2; exit 1; }
    if grep -Eiq "$mingw_runtime" <<<"$mcp_dump"; then
      echo "$mcp needs a MinGW runtime DLL, which is not installed beside the app" >&2
      exit 1
    fi
  fi
else
  echo "warning: no objdump that reads PE files; the library's exports and the imports were not checked" >&2
fi

# Copy the bytes, not a link: the folder is copied to another machine as it is.
rm -f "$dir/msime_host_api.dll"
cp "$library" "$dir/msime_host_api.dll"
if [ -n "$mcp" ]; then
  rm -f "$dir/msime-mcp.exe"
  cp "$mcp" "$dir/msime-mcp.exe"
fi
rm -f "$dir/Use-NSGoSettings.ps1"
cp "$script_dir/Use-NSGoSettings.ps1" "$dir/Use-NSGoSettings.ps1"
# A declaration staged on this machine would claim an edition the Windows install may not be; the switch script copies the installed one.
rm -f "$dir/edition.json"

echo "staged $dir"
