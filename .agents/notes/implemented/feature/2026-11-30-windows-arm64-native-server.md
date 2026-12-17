# Agent Note: Windows on Arm 装原生 ARM64 的 Server 一侧

Status: implemented

## Problem

#11810：Windows on Arm 上只有 64 位 TIP 是原生的（Arm64X，原生 ARM64 进程加载 ARM64 那一半，模拟的 x64 进程加载 ARM64EC 那一半），Server、看门狗、准备程序、WinUI 设置窗口、原生面板、Tauri 面板外壳和 MCP 服务都是 x64，在 Prism 转译下运行。每一次按键都要经 TIP 的管道到 Server，引擎、候选窗绘制和逐键重排都在 Server 里，转译的开销落在打字的路径上；设置窗口和面板启动也慢。维护者在 issue 里同意由同一个安装包按系统架构装原生 ARM64 的一份。

## Decision

同一个安装包同时带 x64 和 ARM64 的 Server 一侧，安装器按机器选：

- **构建**：`Build-RustOutputs.ps1 -Architecture arm64` 产出和 x64 同一组 Rust 产物：开 `onnx-rerank` 和 `local-translation` 的普通宿主（`msime_host_api.dll` 和导入库）、只给 TIP 的 `msime_host_api_tip.dll`、`msime-mcp.exe` 和 Tauri 面板外壳 `MSIME.exe`。全部静态链接 C 运行库：锁里的 ARM64 ONNX Runtime 是 /MT 构建（[逐键重排后端](../architecture/2026-11-01-onnx-rerank-backend.md)）。Arm64X TIP 原生那一半改为导入 `msime_host_api_tip.dll`，与 x64 TIP 导入 TSF 宿主一致，名字照旧是 `<host>_arm64.dll`。`Build-Client.ps1 -Arm64Dependencies <arm64-windows 前缀>` 在 `target/windows-<edition>/arm64/server` 里以 `-A ARM64` 编 Server、看门狗和准备程序，以 `/p:Platform=ARM64` 编 WinUI 设置（`MSIME.Settings.vcxproj` 加了 ARM64 配置），以 `-A ARM64` 编原生面板，连同普通宿主（版本表里的名字）、vcpkg 的 ARM64 运行时 DLL 和 `windows-arm64` 的 sherpa-onnx 运行时一起放进 `arm64/server-bin`，PE 检查要求它们全是 ARM64。不给 `-Arm64Dependencies` 时不构建这一侧，本机构建照旧。
- **暂存**：`Prepare-PackageFiles.ps1` 在 `arm64/server-bin` 存在时（或用 `-ServerArm64ReleaseDirectory` 指定）把它暂存成 `server_exe_arm64`：只有程序文件，资源、词库、插件包、模型和 `edition.json` 只在 `server_exe` 里一份。入口程序、同名 PDB、宿主 DLL 和完整的语音运行时缺一个就在替换旧暂存之前拒绝。`MSIME_REQUIRE_ARM64_SERVER=1` 时缺了这一侧就失败；`release-windows.yml` 和 `Package-SimplySign.ps1`（`-Arm64Dependencies` 为必填）打的发布包总带它。
- **ARM64 的依赖和工具集**：`release-windows.yml` 用 overlay 三元组 `platforms/windows/triplets/arm64-windows.cmake` 装 `arm64-windows` 依赖。固定 baseline 的 vcpkg 工具不认识 Visual Studio 2026 的 v145，会退到 v143（MSVC 14.44），而 runner 镜像里 v143 只装了 x64 的部分，于是悄悄用 x64 编译器编出一堆链接错误。工作流挑出装了 ARM64 编译器和库的最新 MSVC 版本，进入那个版本的 arm64 开发者环境；三元组关掉 vcpkg 自己加载 vcvars，并经链式工具链 `arm64-windows-toolchain.cmake` 指明那个 `cl.exe`。WinUI 设置工程的 x64 配置仍固定 `v143`，ARM64 配置用安装里缺省的工具集（`$(DefaultPlatformToolset)`），原因相同。ARM64 设置窗口的编译器因此跟着镜像升级走，x64 配置编不出 v145 才有的诊断，所以 PR 上的 `Windows native settings` 作业（`ci-platforms.yml`）在 x64 之后按发布参数再完整编一次 ARM64 设置窗口；ARM64 宿主的导入库用 `edition_windows.py host-def` 从同一作业 x64 宿主 DLL 的导出表生成，再由 `lib /MACHINE:ARM64` 产出，不另编 ARM64 的 Rust。
- **安装**：`msime_setup.iss` 在包里有 `server_exe_arm64` 时定义 `HasArm64Server`。在 `IsArm64` 的机器上，`server_exe` 那一条按文件调用 `ServerFileForThisMachine`，跳过全部 `.exe` 和 `.dll`；`tsf_dll\64` 装进 Server 目录的 x64 宿主和运行时 DLL 也跳过；随后 `server_exe_arm64` 那一条装原生 ARM64 的程序，两边都有的非程序文件（设置窗口的资源索引等）由它覆盖成 ARM64 构建的那一份。`ArchitecturesAllowed=x64compatible` 和 64 位安装模式不变，x64 机器上装的东西与以前逐字节相同。VC 运行库的缺失提示在 Windows on Arm 上改为 ARM64 版和 `vc_redist.arm64.exe` 直链；检查的仍是 System32 里那三个 DLL 的版本。
- **签名与符号**：SignPath 认定规则把 `server_exe_arm64` 下有 PDB 的 EXE 和那里的宿主 DLL 算作本项目的二进制（`signpath/msime-payload.xml` 加了两条 `min-matches="0"` 的 include，项目里同名的 artifact configuration 要照样贴回）；SimplySign 和本机测试签名把 `server_exe_arm64` 一起签。`Collect-Symbols.ps1` 把 ARM64 程序的 PDB 放在 `server/arm64`，普通 ARM64 宿主的 PDB 放在 `host-server/arm64`；`host/arm64` 仍是 TIP 那一份。
- **验收**：`release-windows.yml` 的 arm64 作业（`windows-11-arm`）在 `install-smoke.ps1` 里要求 Server 目录的每个 EXE 和 DLL 都是 ARM64（或 Arm64X），然后用 `input-smoke.ps1` 再装一次，以 `--production` 启动装好的 Server、等它的主管道出现，运行发布作业在 ARM64 Server 构建树里编出的 `windows7-tsf-desktop.exe --desktop --own-editor`：探针起一个自己的编辑器进程（顶层窗口里一个 Edit 控件，Windows 11 的 System32 记事本可能只是商店版的启动器，没有 Edit 控件），激活本版本的 TIP，用真实虚拟键打 `nihao`，等 Server 的候选窗出现，按空格后核对上屏的「你好」。`windows-11-arm` 的镜像开机后停在 Windows 11 首次登录的隐私设置页，这个全屏的 `Windows.UI.Core.CoreWindow` 占着前台，谁也激活不了；`input-smoke.ps1` 只在 GitHub Actions 里把占着前台的 CoreWindow 所在的进程逐个关掉（实测依次是 `WWAHost` 的隐私页、`SearchHost` 和 `StartMenuExperienceHost`）。探针激活不了编辑器时先发一次合成的 Alt 松开前台锁再试，仍不行就报出占着前台的窗口类名和进程，失败时冒烟脚本留一张桌面截图作为产物。

### ARM64 Server 的本地翻译经 clang-cl 编 llama.cpp

ARM64 普通宿主和 x64 一样开 `local-translation`，Windows on Arm 上原来经转译可用的本地翻译在原生 Server 里照样可用。难点在 llama.cpp：ggml 用 MSVC 本身（不是 clang-cl）编 ARM 后端时要求 `GGML_NATIVE=ON`，按构建机的 CPU 探测指令集（`ggml/src/ggml-cpu/CMakeLists.txt`），从 x64 构建机交叉编译 ARM64 时这些探测程序根本跑不起来，而 `llama-cpp-sys-2` 对非 Linux 目标固定 `GGML_NATIVE=OFF`，配置直接失败。

所以 `Build-RustOutputs.ps1` 只在 arm64 时设 `CMAKE_TOOLCHAIN_FILE_aarch64_pc_windows_msvc`，指向 `platforms/windows/cmake/aarch64-windows-clangcl.cmake`。整个 Windows 客户端里只有 llama-cpp-sys-2 经 cmake-rs 调 CMake，这个文件只影响它。文件里设 `CMAKE_GENERATOR_TOOLSET ClangCL`：CMake 读完工具链文件才读这个变量，所以它盖过 cmake-rs 在命令行上给的 `-Thost=x64`，Visual Studio 生成器改用 clang-cl 编。clang-cl 走 ggml 的非 MSVC 分支，`GGML_NATIVE=OFF` 时按 armv8-a 的基线编，每一台 Windows on Arm 机器都能跑，代价是用不上 dotprod、i8mm 这类扩展指令。工具链文件会让 cmake-rs 不再自己设交叉编译的系统名，所以文件里照 cmake-rs 的写法补上 `Windows` / `ARM64`。

在 CI 上又踩到两处，都只对 ARM64 设：

- cmake-rs 把 cc 的参数整个塞进 `CMAKE_CXX_FLAGS`，CMake 默认的 `/EHsc` 就没了。MSBuild 下的 cl.exe 缺省仍开 C++ 异常，ClangCL 工具集缺省是关的，llama.cpp 的 `try` / `throw` 全部报错。脚本设 `CXXFLAGS_aarch64_pc_windows_msvc=/EHsc`。
- ARM64 宿主静态链接 CRT（锁里的 ARM64 ONNX Runtime 是 /MT），llama-cpp-sys-2 缺省却按 /MD 编，链接时报 `LNK2038 RuntimeLibrary` 不一致。`LLAMA_STATIC_CRT=1` 让 cmake-rs 往参数里放 `-MT`，但 llama.cpp 的 CMake 策略（CMP0091 为 NEW）按 `CMAKE_MSVC_RUNTIME_LIBRARY` 选运行库，默认的 DLL 版本盖过 `-MT`，所以工具链文件里再设 `CMAKE_MSVC_RUNTIME_LIBRARY MultiThreaded`。

否掉的做法：在 Windows on Arm 的 runner 上原生编并开 `GGML_NATIVE` 会按 runner 的 CPU（带 SVE 的 Neoverse）编，分发到没有这些扩展的 Snapdragon 上会崩；改 `llama-cpp-sys-2` 本身要 fork 上游；ARM64 先不带本地翻译则是功能回退。工具链文件的内容改了不会让 llama-cpp-sys-2 的构建脚本重跑（cargo 只看这个环境变量的值），本机已有 ARM64 构建目录时改它要先 `cargo clean -p llama-cpp-sys-2 --target aarch64-pc-windows-msvc`；CI 每次都是新的构建目录。

## Alternatives considered

- **ARM64 单独出一个安装包** — 每个包只带一种架构，安装器和 x64 完全一样简单，包也小一些。否掉：维护者要的是同一个安装包；分开以后应用内更新、winget、Scoop、Chocolatey 和发布页都要按架构分两份，更新检查（`update_background_request` 不带架构）也要改，而 TIP 已经是两种架构共用一个包的做法。
- **把 `server_exe` 拆成数据和 x64 程序两个目录** — 安装脚本可以按目录选架构，不需要按文件的 Check。否掉：签名、符号、SimplySign、SignPath、安装验收和打包测试都按 `server_exe/<程序>` 认文件，拆开要同时改一整串脚本和 SignPath 的线上配置；按扩展名跳过 x64 程序只要一个函数。
- **ARM64 Server 继续用动态 CRT、给它单独编一份 /MD 的 ONNX Runtime** — 与 x64 一致。否掉：锁里已经有为 ARM64 宿主编好、核对过的 /MT 库，重编一份要再走一次 `onnxruntime-minimal.yml` 和发布；宿主 DLL 静态链接 CRT 对 Server 没有影响，它与 Server 之间只经 C 接口传数据、各自释放各自的内存。
- **Windows on Arm 上装 Arm64EC 的 Server** — Arm64EC 能和 x64 的依赖混用，迁移面小。否掉：Server 的依赖（vcpkg、WinUI、sherpa-onnx）都有原生 ARM64 构建，Arm64EC 只在必须加载 x64 插件时才有意义，而 Server 不加载任何 x64 代码。
- **设置工程的 x64 也改用缺省工具集** — 两种架构同一个编译器，PR 上现有的 x64 构建就能发现 v145 的诊断，不用多编一次。否掉：这会把发布的 x64 设置窗口从 MSVC 14.44 换到 14.5x，改的是发出去的产品，不该由补检查的改动顺带做。
- **ARM64 设置窗口钉死某个 MSVC 版本** — 发布结果可复现，镜像升级不会突然编不过。否掉：Visual Studio 2026 的 v145 只带最新的 ARM64 编译器和库，镜像不保留旧小版本，钉住的版本迟早从镜像里消失，到那时一样要改，而且是在发版当口。

## Consequences

- **收益**：Windows on Arm 上打字路径（TIP 原生那一半、ARM64 宿主、Server 的引擎和逐键重排）全程原生，设置窗口、面板和 MCP 服务也是原生的。x64 机器上的安装结果不变：只有 `HasArm64Server` 时多出的 Check 在非 ARM 机器上恒为真。
- **代价与已知上限**：安装包多带一整套 ARM64 程序（设置窗口自带的 Windows App SDK 运行时占大头）；发布的 rust 作业多编一次 ARM64 的 MCP 和 Tauri，release 作业多编一棵 ARM64 的 Server 树和一份 WinUI。Windows on Arm 的本地翻译按 armv8-a 基线编，比能用扩展指令时慢，见上一节。VC 运行库检查只看版本，不看 System32 里那三个 DLL 是不是 ARM64 能加载的；用户只装过 x64 的 VC 运行库时，安装器可能判为已装而 Server 起不来，遇到这类报告要把检查加上机器类型。SignPath 的线上 artifact configuration 要和仓库里的 `msime-payload.xml` 一起改，否则 SignPath 路线的发布不签 ARM64 的程序。PR 上的设置作业多一次 ARM64 WinUI 构建；它用 GitHub 托管镜像的 v145，与发布用的 Depot 镜像各自升级，两边 MSVC 小版本不一致的那几天，只有新版本才报的诊断仍可能只在 nightly 里出现。

## Verification

- `platforms/windows/tests/tools/build_client.ps1`：不带 `-Arm64Dependencies` 时调用次序只多了 ARM64 的 Rust 产物；带上时核对 ARM64 Server 树的配置（`-A ARM64`、arm64 前缀、宿主导入库、`server-bin` 输出、UIAccess 与 x64 一致）、设置窗口的 `Platform=ARM64`、面板、语音运行时、运行时 DLL 的 PE 检查，非 full 版本的 ARM64 导入库改名，以及 x64 程序混进 `server-bin` 时被拒。
- `platforms/windows/installer/tests/package-files.ps1`：没有 ARM64 输出时不暂存 `server_exe_arm64`、要求它时拒绝；缺 PDB 或语音运行时在替换旧暂存前拒绝；暂存结果不含测试程序和宿主 PDB，资源只在 `server_exe`；输出消失后下一次暂存不留旧的。`signpath-payload.ps1` 核对 ARM64 程序和宿主 DLL 进签名请求、上游二进制不进。`scripts/test-windows-editions.py` 的 ISPP 子集加了 `DirExists`，六个版本照常展开。
- 原生构建、打包和 Windows on Arm 上的装卸与打字由 `release-windows.yml` 在 Windows runner 上验证（PR 上不跑这个工作流，在分支上手动触发只构建）。2026-11-30 在 #12045 的分支上跑通 full：[run 46472784028](https://github.com/metasequoiaime/msime/actions/runs/46472784028) 里 x64 装卸冒烟通过；`windows-11-arm` 上 Server 目录的每个程序都是 ARM64，原生 ARM64 的 Server 启动后完成管道握手和协议协商，探针在自己的原生 ARM64 编辑器里经 Arm64X TIP 用真实按键打出候选并上屏「你好」。
- #12000 的输入探针按版本的 `MSIME_EDITION_LANGID` 生成八位 KLID。现代 Windows 从持有键盘焦点的编辑器进程加载布局，探针确认编辑器语言切换后再激活安装的 TIP。Win7 的旧记事本通过输入语言切换消息进入目标布局。`windows-keyboard-layout-id` 核对中文、日语、越南语和藏语的映射。中文版本继续检查候选窗和「你好」。日语用回车提交「あ」，越南语用合成 Telex 音节和空格核对「hoà」，藏文用合成 Wylie 音节和空格核对「བཀྲ་」。[Windows 布局加载文档](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-loadkeyboardlayoutw)
- ARM64 宿主开 `local-translation` 之后：`build_client.ps1` 核对 ARM64 普通宿主带 `onnx-rerank,local-translation`、构建时设了工具链文件、`/EHsc` 和 `LLAMA_STATIC_CRT=1`，x64 和 x86 的构建不带这些变量，工具链文件里有 ClangCL 和静态运行库两行。2026-12-01 在分支上手动触发 full：[run 46527163080](https://github.com/metasequoiaime/msime/actions/runs/46527163080) 全部通过，rust (arm64) 用 clang-cl 编出 llama.cpp 并链进 ARM64 宿主，`windows-11-arm` 上的装卸和输入冒烟照旧通过。在此之前的两次运行分别失败在 C++ 异常和 CRT 不一致上，就是上面那两处。本地翻译在 Windows on Arm 真机上的推理没有验过。
