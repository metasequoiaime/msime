# Agent Note: 在 Windows 上构建鸿蒙原生库与符号包

Status: implemented

## Problem

上游的鸿蒙原生库构建脚本按 Linux/macOS 写：用 `env VAR=... cargo` 启动交叉编译，NDK 的 clang 是无扩展名的 POSIX 包装脚本。Windows（Git Bash/MSYS）下 cargo 与 cc crate 无法 spawn 这种包装脚本，部分沙箱环境里 `env` 形态还会让 cargo 静默退出（退出码 0、没有产物）；符号回归脚本也只认 `llvm-readelf` 这类无扩展名文件，找不到 Windows 上的 `.exe`。

## Decision

只改构建工具链，不碰运行时行为：

- `platforms/harmony/build-native.sh`：MSYS/CYGWIN 下用 `cygpath -m` 把仓库根转成 `C:/...` 混合路径；NDK 里存在 `<target>-clang.cmd` / `<target>-clang++.cmd` 垫片时用它做 `CC` / `CXX` / linker；交叉编译变量改用 `export VAR=...` 前缀再直接调 `cargo rustc`，避免 `env` 形态在 Windows 沙箱下静默失败。
- `scripts/test-harmony-crash-symbols.py`：探测 `llvm-readelf` / `llvm-nm` / `llvm-addr2line` 与 `<target>-clang` 时同时接受 `.exe`，合成编译的 linker 在 Windows 优先 `.cmd`。
- `platforms/harmony/hvigor/hvigor-config.json5` 与 `platforms/harmony/oh-package.json5` 的 `modelVersion` 跟到 `6.1.1`，与 DevEco 26.0.1 生成的工程模型一致。

## Alternatives considered

- **不改脚本，要求贡献者在 WSL 或 Linux 上构建**：把 Windows 开发机排除在外，而鸿蒙宿主正是在 Windows + DevEco 上开发；CI 跑在 Linux，不会进入 MINGW 分支，问题只会一直留给本地。
- **用批处理或 PowerShell 重写整个构建脚本**：同一套构建要维护两份，容易漂移；现有脚本只加一个 MINGW 分支即可。

## Consequences

- Windows 上构建需要 NDK 目录里存在移植工程生成的 `.cmd` 垫片，缺失时脚本明确报错，而不是静默产出空库。
- Linux/macOS 路径与行为不变；CI 不会进入 MINGW 分支。
- 这些改动来自开鸿分支的实际出包脚本，曾在 Windows Git Bash + DevEco 26.0.1 NDK 下产出 x86_64 未签名 HAP；整理成这个独立 PR 时没有重跑完整原生构建，合并前建议补一次 `build-native.sh arm64-v8a` 与 `x86_64` 的构建记录。
