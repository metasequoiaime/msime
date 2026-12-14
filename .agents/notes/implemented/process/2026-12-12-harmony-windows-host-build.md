# Agent Note: 在 Windows 上构建鸿蒙原生库与符号包

Status: implemented

## Problem

上游的鸿蒙原生库构建脚本按 Linux/macOS 写：用 `env VAR=... cargo` 启动交叉编译，NDK 的 clang 是无扩展名的 POSIX 包装脚本。Windows（Git Bash/MSYS）下 cargo 与 cc crate 无法 spawn 这种包装脚本，部分沙箱环境里 `env` 形态还会让 cargo 静默退出（退出码 0、没有产物）；符号回归脚本也只认 `llvm-readelf` 这类无扩展名文件，找不到 Windows 上的 `.exe`。

## Decision

只改构建工具链，不碰运行时行为：

- `platforms/harmony/build-native.sh`：MSYS/CYGWIN 下用 `cygpath -m` 把仓库根和 `MSIME_OHOS_NDK` 转成 `C:/...` 混合路径；优先复用 NDK 里已有的 `<target>-clang.cmd` / `<target>-clang++.cmd` 垫片，缺失时自动在 `target/ohos-wrappers/` 下生成指向 `clang.exe` / `clang++.exe` 的 `.cmd` 包装（无需手工改动 NDK 安装目录）；交叉编译变量改在子 shell 内用带双引号的 `export` 导出再直接调 `cargo rustc`，避免 `env` 形态在部分 Windows 沙箱下静默失败，也保证含空格的 NDK/仓库路径不被拆词。
- `scripts/test-harmony-crash-symbols.py`：探测默认 NDK、`llvm-readelf` / `llvm-nm` / `llvm-addr2line` 与 `<target>-clang` 时同时接受 `.exe`；读取 `build-native.sh` 时显式使用 UTF-8；Windows 下合成编译的 linker 优先用 NDK 里的 `.cmd`，缺失时在临时目录自动生成指向 `clang.exe` 的 `.cmd` 包装。
- 保持 `platforms/harmony/hvigor/hvigor-config.json5` 与 `platforms/harmony/oh-package.json5` 的 `modelVersion` 为 `6.0.1`，兼容 DevEco 6.0.x 与发版 CI 使用的 6.1.1 CLI。

## Alternatives considered

- **不改脚本，要求贡献者在 WSL 或 Linux 上构建**：把 Windows 开发机排除在外，而鸿蒙宿主正是在 Windows + DevEco 上开发；CI 跑在 Linux，不会进入 MINGW 分支，问题只会一直留给本地。
- **用批处理或 PowerShell 重写整个构建脚本**：同一套构建要维护两份，容易漂移；现有脚本只加一个 MINGW 分支即可。
- **要求贡献者手工往 NDK 安装目录写入 `.cmd` 垫片**：DevEco 安装目录常受管理员权限保护且容易漏文档；改为缺失时自动生成到 `target/ohos-wrappers/` 更可复现。

## Consequences

- Windows 上无需修改 NDK 安装目录即可生成/使用 `.cmd` 包装，若连 `clang.exe` / `clang++.exe` 都缺失则明确报错。
- Linux/macOS 路径与行为不变；CI 不会进入 MINGW 分支。
- 整理成独立 PR 后尚未在 Windows Git Bash + DevEco NDK 下重跑完整原生构建，合并前需补跑 `build-native.sh arm64-v8a`、`build-native.sh x86_64` 与 `python3 scripts/test-harmony-crash-symbols.py --require-tools` 验证。
