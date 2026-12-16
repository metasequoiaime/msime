# Agent Note: Windows 安装包只携带原生界面

Status: implemented

## Problem

Windows 的全部设置和面板已有原生入口。构建仍在两个架构上编译 Tauri，安装器仍检查 WebView2，暴露的任意面板路由也可能落到旧程序。保留这些依赖会让已经使用原生界面的用户继续装一个不再被调用的宿主。

## Decision

`ShellSurfaces.h` 与 `PanelRoutes.h` 使用同一份面板路由集合。现代产品选择 WinUI 设置和原生面板，Win7 选择两个兼容宿主。无效面板路由不启动进程。显式 `MSIME_CLIENT_SETTINGS_COMMAND` 只覆盖设置路径。表情和键盘遇到宿主缺失或创建失败时，由 Server 调用系统表情或屏幕键盘。

Windows 构建从 Rust 产物中移除 `MSIME.exe` 与前端打包步骤。完整包、轻量包和 ARM64 暂存都排除缓存里可能残留的旧文件。升级只从当前版本的安装目录删除旧程序和加载器。安装器保留 ARM64 检查，移除 WebView2 探测，winget、Scoop 和 Chocolatey 的模板同时更新。卸载选择清理本用户数据时仍沿用旧标识，以处理旧账户和本机语音模型文件。

## Alternatives considered

- 继续打包旧宿主并用环境变量手动选择。保留切回的余地，但没有当前的产品入口需要它；体积、构建、运行库前置条件和两套路由仍需维护。
- 只删安装器的前置提示。安装更快，但没有去掉随包二进制，旧产物也会从增量构建目录混进暂存。构建、暂存、升级与入口在同一切片收口。

## Consequences

Windows 面板的共享业务继续由 Rust 提供。Linux 和 macOS 仍有共享桌面宿主，继续使用原有构建。旧安装目录里的二进制在升级时清理，系统自己的 WebView2 保留给其他应用。历史阶段见 [现代原生面板开关](../feature/2026-11-03-windows-native-panel-host-switch.md) 与 [表情迁移](2026-12-15-windows-native-emoji.md)。
