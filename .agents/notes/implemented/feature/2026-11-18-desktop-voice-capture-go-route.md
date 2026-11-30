# Agent Note: 桌面录音设备查询切到 Go 路由

Status: implemented

## Problem

Go 已经提供 macOS CoreAudio 和 Linux PulseAudio、PipeWire、ALSA 的 `desktop.voice_capture_devices` 实现，并用注入式 runner 覆盖了排序、去重、边界和失败行为，但路由表仍把该方法交给 Rust。桌面设置进程因此没有使用现有 Go 采集器。

## Decision

在 macOS 和 Linux 上把 `desktop.voice_capture_devices` 路由到 Go，复用现有平台采集器。Windows 保留 Rust 路由，因为 Windows 的录音设备查询属于另一个 host-api 导出，尚未完成相同的 Go 宿主适配。真实 Router 入口测试只发送拒绝参数，验证路由和 Rust 回滚而不读取或暴露当前机器的设备标识。

## Alternatives considered

继续保留 Rust 路由会让已经完成的 Go 采集器无法服务设置页。用真实无参数调用作为 Router 测试会把设备名称带入测试输出并依赖每台机器的硬件，因此采用拒绝参数锁住入口，平台采集器的完整行为继续由注入式单测覆盖。把 Windows 一并切换会越过尚未完成的 Windows 适配和真机验收。

## Consequences

macOS/Linux 设置进程的录音设备列表由 Go 生成，错误时仍遵循各平台已有的空列表语义。测试不读取真实设备数据，Rust fallback 可通过 `MSIME_CORE_ROUTE=desktop.voice_capture_devices=rust` 恢复。Windows 继续使用 Rust。

## Verification

运行 `core/platform/linux`、`core/platform/macos`、`core/svc` 和 `core/router` 的 Go vet、race 测试、路由生成测试及 Linux/Windows 交叉 vet。真实设备列表的 Router 无参数差分回放仍需在独立设备环境执行，当前入口测试明确不触碰硬件。
