# Agent Note: macOS 与 Linux 录音设备 ABI 别名迁到 Go

Status: implemented

## Problem

`voice_capture_devices` 是 host-api 的旧 ABI 入口，macOS 和 Linux 已经有完整的 Go 设备枚举实现，但这个别名仍由 Rust 处理。两个入口返回同一份设备列表，保留双实现会让设置应用的不同调用路径使用不同 owner。

## Decision

在现有 macOS/Linux `desktop.voice_capture_devices` handler 上注册 `voice_capture_devices` 别名，路由表仅在 `darwin` 和 `linux` 切到 Go。Windows 的 WASAPI 枚举和 Android 行为继续使用 Rust。

## Alternatives considered

继续让旧 ABI 走 Rust会保留重复的系统设备枚举。把 Windows 的枚举也切到现有 handler 会返回错误平台数据，因此不扩大 Windows 范围。

## Consequences

macOS 与 Linux 的两个录音设备入口共用同一套注入式设备枚举和参数校验，原有 C ABI 调用方无需修改。Windows 和 Android 保留 Rust 路由，逐平台回退范围清晰。

## Verification

macOS 主机 svc/router 测试、`voice_capture_devices` Router 默认 Go 与 Rust 回退、Android/Linux/Windows 目标 vet 和路由生成检查通过。
