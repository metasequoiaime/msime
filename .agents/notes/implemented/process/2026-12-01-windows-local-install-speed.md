# Agent Note: Windows 本机编译安装提速

Status: implemented

## Problem

[本机一键编译安装](2026-11-20-windows-local-install-shortcuts.md)把 `installer/test.ps1`、`test-light.ps1` 变成了不带参数就能跑，但一次跑下来要一个半小时。2026-12-01 在开发机上同步 454 个提交后跑了一次完整包，按 `target/` 里各产物的修改时间还原：

| 阶段 | 耗时 |
|---|---|
| Rust x64（宿主、MCP、Tauri 面板、TSF 宿主） | 约 30 分钟 |
| Rust x86 | 约 19 分钟 |
| Rust arm64 | 约 32 分钟 |
| C++（x64 Server/TSF/设置/面板、x86 TSF、Arm64X TSF） | 约 13 分钟 |
| 暂存、签名、编安装包 | 约 2 分钟 |

慢的是 Rust：`Build-Client.ps1` 每次都编三个架构，而 x64 开发机上 ARM64 根本用不上；每个架构里宿主（带 `onnx-rerank` 等特性）、MCP、Tauri 面板和静态 CRT 的 TSF 宿主各自的特性组合或 RUSTFLAGS 不同，`target/x86_64-pc-windows-msvc/release/deps` 里同一天新生成了四份不同哈希的 tokio；release 不开增量编译、带完整调试信息，改一行工作区代码，链接到它的几份产物都要整体重编。`-RustOutputs` 能跳过 Rust，但要自己判断产物与源码是否同源，判断错了 Server 和 TSF 的协议对不上，所以平时没人敢用。

维护者要求本机测试仍然走打包和安装（完整包或轻量包），不接受直接替换已安装文件的捷径。

## Decision

只改本机入口的缺省做法，发布构建（`release-windows.yml` 直接调 `Build-RustOutputs.ps1` 和 `Build-Client.ps1`）不受影响：

- **默认不构建 ARM64。** `Build-Client.ps1 -SkipArm64` 只编 x64、x86 的 Rust，不编 Arm64X TIP；`Prepare-PackageFiles.ps1 -SkipArm64` 不暂存 `tsf_dll\arm64`，也不收原生 ARM64 Server。`msime_setup.iss` 按 `tsf_dll\arm64` 是否存在定义 `HasArm64Tip`：没有时不编那两条 Arm64X 安装条目，`InitializeSetup` 在 Windows on Arm 上弹框拒绝安装，不会装出一个打不了字的输入法。入口加 `-Arm64` 恢复三个架构。
- **Rust 一半按输入指纹复用。** `Invoke-LocalInstall.ps1` 自己按架构调 `Build-RustOutputs.ps1`，把指纹写在 `target/windows-rust/local-install-inputs.sha256`。指纹覆盖仓库里除 `platforms/`、`.agents/`、`docs/`、`.github/`、`*.md` 以外的已跟踪文件（取暂存区 blob；工作区改过、删掉和未跟踪的文件按内容另算），加上 `platforms/` 下 Rust 构建确实会读的 `Build-RustOutputs.ps1`、`platforms/windows/cmake/` 和 `platforms/linux/build-revision.txt`（`crates/client-services/build.rs` 读它），以及目标版本、架构列表、`rustc -V`、`cargo -V`。指纹一致且各架构的关键产物都在就整段跳过 Rust；编之前先删旧指纹，中途失败不会留下可复用的半成品。`-RebuildRust` 强制重编；显式给了 `-RustOutputs` 时照旧不看指纹。
- **本机 Rust 用增量编译。** `Build-RustOutputs.ps1 -LocalDevelopment` 经 `CARGO_PROFILE_RELEASE_INCREMENTAL=true`、`CARGO_PROFILE_RELEASE_CODEGEN_UNITS=256`、`CARGO_PROFILE_RELEASE_DEBUG=line-tables-only` 调 release，结束时恢复调用方的环境。x86 的普通宿主和 TSF 宿主曾经只差 `+crt-static`，工作区 crate 落在同一个增量目录（`target/i686-pc-windows-msvc/release/incremental/msime_engine-*` 只有一个），rustc 每个目录只留最新会话，两次构建互相清掉对方的缓存：实测改一行引擎代码后两次各三分半钟、编的都只有 4 个 crate。所有宿主改为静态链接 CRT 之后（[静态 CRT](../architecture/2026-12-02-windows-static-crt.md)），x86 两份宿主的特性和 RUSTFLAGS 完全相同，第二次构建直接复用第一次的产物，不再互相清缓存，所以本机构建也不再给 TSF 宿主另加 `-C metadata`。x64 的普通宿主带 `onnx-rerank` 等特性，本来就分开。
- **CMake 并行度取逻辑处理器数。** `Build-Client.ps1 -Parallel` 缺省仍是 4，入口传 `[Environment]::ProcessorCount`。
- **安装包用快速压缩。** 前几项做完后，最大的一块是 ISCC 压缩（每次固定 1 分半）。`Compile-Installer.ps1 -FastCompression` 传 `/DFastCompression=1`，`msime_setup.iss` 据此改用 `lzma2/fast`，仍是固实压缩；入口总是传，发布构建不传。在同一份暂存好的轻量包上用 Inno Setup 7 对比：`lzma2` 1 分 32 秒、94 MB；`lzma2/fast` 16 秒、118 MB；`zip` 22 秒、136 MB；不压缩 3 秒、402 MB。不压缩虽然最快，但每次构建都要写 400 MB，所以选 `lzma2/fast`。
- 入口结束时打印各阶段耗时，下次慢在哪里一眼能看到。

`tests/installer_entry.ps1` 在临时 git 工作区里核对指纹：首次编、不变复用、只改原生代码复用、改或新增 crates 下的文件重编、换版本重编、`-RebuildRust`、产物缺失重编、Rust 阶段失败后不留指纹。`tests/tools/build_client.ps1` 核对 `-SkipArm64` 不碰任何 ARM64 目标、`-Parallel` 到达每个 CMake 构建、`-LocalDevelopment` 的三个变量只在构建期间生效；`package-files.ps1` 核对 `-SkipArm64` 的暂存结果和它与 `MSIME_REQUIRE_ARM64_SERVER` 互斥；`lifecycle.ps1` 核对安装脚本只在暂存了 Arm64X TIP 时编入那两条条目，否则在 Windows on Arm 上拒绝安装。

## Alternatives considered

- **开发用的快速部署：不打包，停掉 Server 后把新的 EXE/DLL 直接拷进安装目录。** 只改 C++ 时一两分钟就能看到效果，是最快的循环。维护者明确要求本机测试照样出完整包或轻量包、走安装程序，所以不做。
- **在 `Cargo.toml` 里加一个 `windows-local` profile。** 比环境变量更显式，但产物目录随 profile 名变成 `target/<triple>/windows-local`，而 Tauri CLI 2.12 的 `tauri build` 找产物时只认 `release`/`debug`（二进制里找不到处理 `--profile` 的痕迹），面板外壳收不到；环境变量调 release 不动目录，Tauri 和收集步骤都不用改。
- **默认也不编 x86。** x86 只给 32 位程序里的 TIP，省下的时间不少，但包里不带 32 位 TIP，32 位程序里就没有和这次 Server 同源的输入法可用，Server 协议一变就出错。保留。
- **把宿主、MCP 和 Tauri 合进一次 cargo 调用，减少依赖树重复编译。** 特性合并会改变发布产物的内容（MCP 跟着带上 `onnx-rerank`），TSF 宿主的 `+crt-static` 也必须单独编一遍；收益只在首次编译，指纹复用之后不常发生。不做。

## Consequences

2026-12-01 在同一台开发机上用 `test-light.ps1 -NoInstall` 实测（16 逻辑处理器）：

| 场景 | 总耗时 | Rust x64 | Rust x86 | C++ | 编安装包 |
|---|---|---|---|---|---|
| 首次（release 参数变了，依赖整体重编一次） | 42 分钟 | 29.5 分钟 | 10.5 分钟 | 15 秒 | 1.5 分钟 |
| 什么都没改 | 2 分钟 | 跳过 | 跳过 | 13 秒 | 1.5 分钟 |
| 引擎加一行，x86 增量目录分开之前 | 12 分钟 | 2.7 分钟 | 7.4 分钟 | 15 秒 | 1.5 分钟 |
| 引擎加一行，分开之后 | 4.5 分钟 | 1.3 分钟 | 1.3 分钟 | 14 秒 | 1.5 分钟 |
| 什么都没改，加上快速压缩 | 44 秒 | 跳过 | 跳过 | 13 秒 | 17 秒 |

前四行是换快速压缩之前测的；改 Rust 的情形换上快速压缩后同样省下约 1 分 15 秒。

指纹最初把工作区改过的文件记成「暂存区 blob + 工作区内容」两行，提交之后只剩新的 blob 一行，内容没变指纹却变了，提交完第一次运行白白增量重编一次 Rust（实测 2.5 分钟）。现在每个路径只记一份内容（改过或未跟踪的取工作区内容，删掉的不记，其余取暂存区 blob），`installer_entry.ps1` 核对提交改动和提交删除之后都复用。

本机打出的包缺省不能装在 Windows on Arm 上，要在 ARM 机器上验证时必须加 `-Arm64`，或者用 CI 的发布构建。指纹排除了 `platforms/` 下除上面三处以外的文件：将来如果有 crate 的构建脚本或 `include_*!` 读 `platforms/` 下别的文件，要把它加进 `Get-RustInputFingerprint` 的 `narrow` 列表，否则改了它不会触发重编。本机 Rust 产物的调试信息只有行号表，本机崩溃转储里看不到局部变量；要完整符号就用 `Build-Client.ps1` 直接构建。
