# Agent Note: Windows 全部二进制静态链接 C 运行库，安装器不再要求 VC++ 运行库

Status: implemented

## Problem

Windows 安装器自 #11184 起在安装前读取原生 `System32` 里的 `msvcp140.dll`、`vcruntime140.dll` 和 `vcruntime140_1.dll`，任一缺失或低于 `14.51.36244.0` 就阻止安装（[安装前拒绝过旧 VC 运行库](../../archived/bug-fix/2026-11-09-windows-vc-runtime-preflight.md)、[诊断不完整的 VC++ 运行库](../../archived/bug-fix/2026-11-18-windows-vc-runtime-incomplete-install.md)）。这道检查的起因是 #11126：TSF 进入 Explorer 时用的是系统里 14.29 的动态 CRT，切换输入法导致 Explorer 退出。

两天后的 [TSF 宿主静态 CRT 隔离](../bug-fix/2026-11-18-windows-qq-crt-isolation.md)让进入第三方进程的 TSF DLL 和 `_tip` 宿主都静态链接 CRT，#11126 的根源已经不在了，但安装前检查留了下来。之后只剩我们自己的进程还动态链接 CRT：x64 的 Server、看门狗、准备程序、WinUI 设置窗口、原生面板、Tauri 面板外壳、普通宿主 DLL、MCP 服务，x86/x64/ARM64 的 vcpkg 依赖 DLL（curl、fmt、zlib），以及上游 `/MD` 版的 sherpa-onnx 语音运行库。

这道检查一再挡住装好了运行库的用户：#11561 装了 14.52.37029 仍被拒（`vcruntime140_1.dll` 缺失而注册表显示已安装），Windows 0.7.0 发布当天又有用户反馈装了运行库仍被拦（微软当前的 x64 redist 是 14.52.37029，高于下限）。修复系统级共享组件对普通用户门槛很高，提示再清楚也只是把问题交给用户。

## Decision

安装包里的每个 EXE 和 DLL 都静态链接 C 运行库，安装器删除 Visual C++ 运行库检查，WebView2 的可选继续提示保持不变。

- **Rust**：`Build-RustOutputs.ps1` 对 x64、x86、ARM64 的每一次构建（普通宿主、`_tip` 宿主、`msime-mcp`、Tauri 外壳）都设 `-C target-feature=+crt-static` 和 `LLAMA_STATIC_CRT=1`。llama.cpp 的 CMake 用 `CMAKE_MSVC_RUNTIME_LIBRARY` 选运行库，默认是 DLL 版，会压过 cmake-rs 塞进 `CMAKE_CXX_FLAGS` 的 `/MT`，所以 x64 经 `cmake/x86_64-windows-static-crt.cmake`（`CMAKE_TOOLCHAIN_FILE_x86_64_pc_windows_msvc`）设成 `MultiThreaded`，ARM64 原本的 ClangCL 工具链文件里已有同样的设置。
- **ONNX Runtime**：`onnxruntime-minimal.yml` 的 x64 变体改为 `x64-crt-static`（`--enable_msvc_static_runtime`），产物以新文件名 `onnxruntime-x86_64-pc-windows-msvc-crt-static.lib.gz` 追加到 `onnxruntime-minimal-1.24.4-r3` release，`resources/onnxruntime-minimal.lock.json` 指向它；旧的 `/MD` 文件不删，旧提交的锁仍能取到。
- **C++**：`Build-Client.ps1` 给主工程、ARM64 Server 树和原生面板的 CMake 配置都传 `-DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded$<$<CONFIG:Debug>:Debug>`；`MSIME.Settings.vcxproj` 的 `RuntimeLibrary` 设为 `MultiThreaded`。CI 里只编测试的构建树不受影响，仍用各自的 `*-static-md` triplet。
- **vcpkg**：发布用 `x64-windows-static`、`x86-windows-static` 和覆盖三元组 `triplets/arm64-windows-static.cmake`（静态库、静态 CRT），依赖编进二进制，Server 目录不再有 `libcurl.dll`、`fmt.dll`、`zlib1.dll`。
- **语音运行库**：`resources/voice-runtime.lock.json` 的 Windows 三项改用上游 sherpa-onnx v1.13.8 的 `shared-MT-Release` 归档，`sherpa-onnx-c-api.dll`、`onnxruntime.dll`、`onnxruntime_providers_shared.dll` 只导入系统 DLL。
- **门禁**：`release-windows.yml` 在暂存安装包之后运行 `Test-StaticRuntime.ps1`，用 `dumpbin /DEPENDENTS` 扫描 `server_exe`、`server_exe_arm64`、`tsf_dll`、`app_data` 下的全部 PE（包括 Windows App SDK 和插件这些不是我们编译的文件），导入 `vcruntime140*`、`msvcp140*`、`concrt140`、`vccorlib140`、`vcomp140` 中任何一个就失败。Universal CRT（`ucrtbase.dll`、`api-ms-win-crt-*`）是 Windows 10 起的系统组件，允许导入。
- **安装器与包管理器**：删除 `VcRuntimePrerequisite.iss`、`tests/vc-runtime-native.ps1`、`tests/vc-runtime-probe.iss` 和 CI 中的探针步骤；`InitializeSetup` 只查 WebView2。winget 去掉 `Microsoft.VCRedist.2015+.x64`，Chocolatey 去掉 `vcredist140`，Scoop 的说明同步。`scripts/test-installer-prerequisites.py` 反过来钉住安装器不再提到 VC 运行库。

Windows 7 产品线不在本次范围：它有自己的 `release-windows7.yml`、`*-static-md` 依赖和随应用的运行库，安装器对它本来就跳过前置检查。

## Alternatives considered

- **保留检查，改进诊断**（#11561 时的做法）：检查本身没有错，系统运行库确实可能残缺。但 TSF 已经静态链接后，它保护的只剩我们自己的进程，而这些进程完全可以不依赖系统运行库；继续让用户修系统组件是把我们能消除的依赖转嫁给用户。
- **把 `vc_redist.x64.exe` / `vc_redist.arm64.exe` 打进安装包，检测不过时静默安装**：用户不用自己下载，但安装包多约 25 MB，要以管理员身份改动系统共享组件、处理它要求重启和安装失败的情况；并且 #11561 那样注册表与文件不一致的机器上，redist 安装器可能认为已装好而什么都不做。
- **混合 CRT（静态 vcruntime、动态 UCRT）**：二进制更小，UCRT 随系统更新。但要在每条构建路径上额外调整默认库（`/NODEFAULTLIB:libucrt.lib /DEFAULTLIB:ucrt.lib`），Rust、cmake-rs、vcpkg、MSBuild 各写一遍；全静态只需各家现成的开关，门禁也照样允许 UCRT 导入，以后需要时可以再收窄。

## Consequences

- 用户安装时不再需要也不再被要求安装 Visual C++ 运行库；系统里的运行库是否残缺、版本高低都不影响输入法。
- 每个二进制自带一份 CRT，单个文件大几百 KB；各模块的 CRT 堆彼此独立，跨 DLL 边界不能互相释放内存。宿主 API 本来就是 C ABI，由分配方释放，这一约束没有变化。
- 构建工具链升级不再需要同步安装器的版本下限，原先「CI 核对声明下限不低于实际 CRT」的检查一并删除。
- 新增的二进制或依赖若用 `/MD` 编译，`Test-StaticRuntime.ps1` 会让发布失败；引入预编译的第三方 DLL 时要选它的静态 CRT 版本。
- `onnxruntime-minimal-1.24.4-r3` release 上同时留着 x64 的 `/MD` 和 `/MT` 两份库；旧文件只为旧提交的锁保留。
- 已经装着旧版本的用户不受影响；升级时安装器不再检查运行库，旧版本留在系统里的 VC 运行库也不会被卸载。
