# Agent Note: PR 上用 MSVC 编译 Windows 根工程的全部目标

Status: implemented

## Problem

`platforms/windows` 根工程（TSF、Server、看门狗和两百多个原生测试）在 PR 上只由 Windows GNU cross build 作业用 MinGW 编译，`-Wall -Wextra -Werror` 不报 MSVC `/W4 /WX` 特有的诊断。Windows native settings 作业虽然跑在 MSVC 上，但只编设置工程、Win7 设置与面板和 `platforms/windows/compat`；`Build-Client.ps1` 也只编产品目标。#12546 修的 C4456（`tests/ui/shell_surfaces.cpp` 里的循环变量遮蔽外层 `panel`）因此过了 PR，直到 Win7 发版构建 `windows7-shell-surfaces` 才失败。

## Decision

在 Windows native settings 作业末尾加一步，用 MSVC 编译根工程：`MSIME_WINDOWS7_CLIENT=OFF` 编全部目标；`MSIME_WINDOWS7_CLIENT=ON` 只编随这个开关改变编译的目标（`msime-windows-server` 及其使用者、`msime-client-server`、`windows7-emoji-font`、只在 ON 时存在的 `windows7-websocket-runtime`）。依赖用 Win7 发版清单 `platforms/windows/compat/vcpkg.json` 与 `x64-windows-static-md`，它是现代清单的超集，两种配置共用一份安装；宿主导入库复用同一作业里 `cargo build -p msime-host-api` 的产物。只编译不跑 ctest。

## Alternatives considered

- **新开一个独立的 Windows 作业**：最强理由是与设置作业并行，不拉长关键路径。但它要再冷编一次 Rust 宿主（同一作业里已经有现成的导入库）、再占一台 GitHub 托管的 Windows runner 并重新准备 vcpkg；放进现有作业只多出 C++ 的编译时间，因此不采用。
- **ON 也编全部目标**：最强理由是不必维护目标列表，新增依赖开关的目标会自动覆盖。但除列出的目标外其余源码与开关无关，再全编一遍只是在本来就贴着超时的作业里重复编译同样的源码；`windows7-shell-surfaces` 无论开关都按 Win7 定义编译，OFF 那一遍已覆盖。代价是新增依赖开关的目标要手动加进列表，工作流注释写明了这一点。
- **用现代清单 `platforms/windows/vcpkg.json` 与静态 CRT triplet 编 OFF、Win7 清单编 ON**：最强理由是与 `Build-Client.ps1` 的发版配置完全一致。但两份 vcpkg 安装要各编一次 curl，而这一步只检查编译诊断，CRT 链接方式不影响它要抓的问题，因此不采用。

## Consequences

MSVC 才有的编译错误（警告即错误）在 PR 上就会让 Windows native settings 失败，不再留到发版。作业时长增加这一步的编译时间，`timeout-minutes` 随之调整。新增在 `CMakeLists.txt` 里依赖 `MSIME_WINDOWS7_CLIENT` 的目标时，要同时加进工作流里的 ON 目标列表，否则 ON 配置下的变化仍只在 Win7 发版时才被编译。
