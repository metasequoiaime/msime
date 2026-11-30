# Agent Note: Windows shell area 切到 Go 路由

Status: implemented

## Problem

Go 已经实现 Windows 设置上下文、目录打开和输入法重启入口，并覆盖了合成环境下的路径、安全和失败行为，但路由表仍把三个方法交给 Rust。

## Decision

在 Windows 上把 `windows.shell_context`、`windows.open_directory` 和 `windows.restart_input_method` 路由到 Go，保留逐方法 Rust 回滚。入口测试只使用拒绝参数，不打开 Explorer、不写 named pipe、不重启输入法。

## Alternatives considered

继续保留 Rust 会让完整 Go Windows shell area 闲置。用合法调用作为本机测试会触发 Explorer 或 Server watchdog，因此只在 Windows 交叉编译中验证入口和描述，真实 Windows 验收另行执行。

## Consequences

Windows 设置进程的 shell 方法进入 Go 路径，真实系统调用仍由现有 platform 适配器负责，问题时可以逐方法退回 Rust。Windows 真机验证仍待补。

## Verification

运行 Linux/Windows GOOS vet、路由生成测试以及 Windows 目标测试编译。Windows 真机上的 Explorer、named pipe 和输入法重启未在本切片执行。
