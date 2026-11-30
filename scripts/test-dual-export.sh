#!/usr/bin/env bash
# 比较实际链接产物：引擎导出必须完整，客户端与设置导出必须保持 P1 基线。
set -euo pipefail
cd "$(dirname "$0")/.."
host=$(timeout 60 rustc -vV | sed -n 's/^host: //p')
target=${1:-$host}
profile=${2:-dev}
case "$profile" in dev) output=debug; profile_args=() ;; release) output=release; profile_args=(--release) ;; *) exit 2 ;; esac
case "$target" in
  *-apple-darwin) extension=dylib; prefix=lib; features=scripts ;;
  *-apple-ios) extension=dylib; prefix=lib; features= ;;
  *-linux-android) extension=so; prefix=lib; features= ;;
  *-unknown-linux-gnu) extension=so; prefix=lib; features=scripts ;;
  *-pc-windows-gnu) extension=dll; prefix=; features=scripts ;;
  *) echo "Unsupported target: $target" >&2; exit 2 ;;
esac
if [ -n "${LLVM_NM:-}" ]; then
  nm_tool=$LLVM_NM
elif command -v llvm-nm >/dev/null; then
  nm_tool=$(command -v llvm-nm)
elif [ -x /opt/homebrew/opt/llvm/bin/llvm-nm ]; then
  nm_tool=/opt/homebrew/opt/llvm/bin/llvm-nm
else
  nm_tool=$(command -v nm)
fi
command -v "$nm_tool" >/dev/null
objdump_tool=${LLVM_OBJDUMP:-$(dirname "$nm_tool")/llvm-objdump}
readobj_tool=${LLVM_READOBJ:-$(dirname "$nm_tool")/llvm-readobj}
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
limit=${DUAL_EXPORT_TIMEOUT:-3600}
feature_args=()
if [ -n "$features" ]; then feature_args=(--features "msime-engine-capi/$features"); fi
# iOS/Android 的发布配置带 ONNX；调用方按各平台脚本提供同一版本的 ORT_LIB_LOCATION。
case "${DUAL_EXPORT_ONNX:-0}" in
  0) ;;
  1) feature_args+=(--features msime-host-api/onnx-rerank) ;;
  *) echo "DUAL_EXPORT_ONNX must be 0 or 1" >&2; exit 2 ;;
esac
# 工具链、NDK 的 CC/AR/linker 与容器挂载由调用方提供，所有目标均使用相同的比较规则。
target_args=()
root=${CARGO_TARGET_DIR:-target}/$output
if [ "$target" != "$host" ]; then
  target_args=(--target "$target")
  root=${CARGO_TARGET_DIR:-target}/$target/$output
fi
symbols() {
  local file=$1 family=$2 destination=$3
  # 动态库检查加载器实际可见的导出，不能把只在完整符号表里存在的隐藏符号算作已导出。
  case "$file" in
    *.so)
      timeout 120 "$nm_tool" --dynamic --extern-only --defined-only "$file" >"$scratch/nm.txt"
      awk -v family="$family" '$2 ~ /^[TW]$/ && index($3, family)==1 { print $3 }' "$scratch/nm.txt" >"$scratch/names"
      ;;
    *.dylib)
      timeout 120 "$objdump_tool" --macho --exports-trie "$file" >"$scratch/nm.txt"
      awk -v family="$family" '{ name=$2; sub(/^_/, "", name); if (index(name, family)==1) print name }' "$scratch/nm.txt" >"$scratch/names"
      ;;
    *.dll)
      timeout 120 "$readobj_tool" --coff-exports "$file" >"$scratch/nm.txt"
      awk -v family="$family" '$1 == "Name:" && index($2, family)==1 { print $2 }' "$scratch/nm.txt" >"$scratch/names"
      ;;
    *.a)
      timeout 120 "$nm_tool" --extern-only --defined-only "$file" >"$scratch/nm.txt" 2>"$scratch/nm.err"
      awk -v family="$family" '$2 ~ /^[TW]$/ { name=$3; sub(/^_/, "", name); if (index(name, family)==1) print name }' "$scratch/nm.txt" >"$scratch/names"
      ;;
    *) echo "Unknown library format: $file" >&2; return 2 ;;
  esac
  LC_ALL=C sort -u "$scratch/names" >"$destination"
  test -s "$destination"
}
# 基线取固定提交的声明，不能拿被测分支自己的清单当期望。
timeout 60 git show 4384f7f2:crates/host-api/include/msime_client.h >"$scratch/client.h"
timeout 60 git show 4384f7f2:crates/settings-host/src/lib.rs >"$scratch/settings.rs"
timeout 60 git show 4384f7f2:crates/host-api/src/ffi.rs >"$scratch/ffi.rs"
# 头文件按目标区分 Windows 与 Unix 的导出；预处理固定基线后再读声明，不能把 Windows 专属函数要求到 Linux 上。
cpp_args=()
case "$target" in *-pc-windows-*) cpp_args=(-D_WIN32) ;; esac
timeout 60 "${CLANG:-clang}" -E -P -x c "${cpp_args[@]}" "$scratch/client.h" >"$scratch/client-preprocessed.h"
timeout 60 python3 - "$scratch" "$target" <<'PY'
import pathlib, re, sys
root = pathlib.Path(sys.argv[1])
for stem, family in [('client', 'msime_client_'), ('settings', 'msime_settings_host_')]:
    suffix = '.rs' if stem == 'settings' else '.h'
    text = (root / ('client-preprocessed.h' if stem == 'client' else stem + suffix)).read_text()
    pattern = r'\bfn\s+(' + family + r'[a-z_0-9]+)\s*\(' if stem == 'settings' else r'\b(' + family + r'[a-z_0-9]+)\s*\('
    names = set(re.findall(pattern, text))
    # static inline 便利函数没有动态导出。
    for line in text.splitlines():
        if 'static inline' in line:
            names.difference_update(re.findall(r'\b(' + family + r'[a-z_0-9]+)\s*\(', line))
    if stem == 'client' and sys.argv[2].endswith('-linux-android'):
        # 固定基线的 ffi.rs:1067 已排除 Android 手写模块，头文件只说明由 ML Kit 提供，没有相应预处理条件。
        assert '#[cfg(not(target_os = "android"))]\npub mod handwriting;' in (root / 'ffi.rs').read_text()
        names.remove('msime_client_handwriting')
    if not names:
        raise SystemExit('empty baseline: ' + stem)
    (root / (stem + '.expected')).write_text(''.join(n + '\n' for n in sorted(names)))
PY
# 在耗时编译之前捕获固定基线；其它 worktree 的远程同步不得改变本次比较已取到的期望值。
packages=(-p msime-host-api -p msime-engine-capi)
case "$target" in *-apple-ios|*-linux-android) ;; *) packages+=(-p msime-settings-host) ;; esac
timeout "$limit" env CARGO_PROFILE_DEV_STRIP=none CARGO_PROFILE_RELEASE_STRIP=none cargo build "${target_args[@]}" "${profile_args[@]}" "${feature_args[@]}" "${packages[@]}"
artifacts=("$root/${prefix}msime_host_api.$extension" "$root/libmsime_host_api.a")
engine="$root/${prefix}msime_engine_capi.$extension"
settings="$root/${prefix}msime_settings_host.$extension"
case "$target" in
  *-apple-ios)
    # iOS 产品静态链接；settings-host 只声明 cdylib/rlib，没有可供 iOS 验证的 archive，也不属于 iOS 产品。
    artifacts=("$root/libmsime_host_api.a")
    engine="$root/libmsime_engine_capi.a"
    settings=
    ;;
  *-linux-android)
    # Android 的 NSGo 设置经宿主通道和 JNI 调 host-api，产品不包含桌面 settings-host 库。
    settings=
    ;;
esac
symbols "$engine" msime_engine_ "$scratch/engine.expected"
for artifact in "${artifacts[@]}"; do
  symbols "$artifact" msime_engine_ "$scratch/engine.actual"
  diff -u "$scratch/engine.expected" "$scratch/engine.actual"
  symbols "$artifact" msime_client_ "$scratch/client.actual"
  diff -u "$scratch/client.expected" "$scratch/client.actual"
  echo "PASS $artifact"
done
if [ -z "$settings" ]; then
  echo "settings-host is a desktop transition library; no mobile product library is declared"
  exit 0
fi
symbols "$settings" msime_engine_ "$scratch/settings.engine"
echo "Transitional settings-host engine exports: $(wc -l <"$scratch/settings.engine")"
for family in client settings; do
  case "$family" in client) name=msime_client_ ;; settings) name=msime_settings_host_ ;; esac
  symbols "$settings" "$name" "$scratch/$family.actual"
  diff -u "$scratch/$family.expected" "$scratch/$family.actual"
done
