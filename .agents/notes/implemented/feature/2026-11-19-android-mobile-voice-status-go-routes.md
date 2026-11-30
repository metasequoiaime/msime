# Agent Note: Android 移动语音状态路由到 Go

Status: implemented

## Problem

`mobile_voice_status`、`mobile_voice_polish_status` 和 `mobile_voice_policy` 的共享 Go 实现已经覆盖桌面，但 Android 仍由 Rust dispatcher 处理。三个入口只计算状态文案和服务策略，不读取设备、凭据、文件或网络。

## Decision

把三个移动语音状态入口的 Go 路由范围扩展到 Android。继续复用 `core/providers/voice` 的状态规则，iOS 保留 Rust，逐方法 `MSIME_CORE_ROUTE` 回退保持可用。

## Alternatives considered

继续让 Android 走 Rust 会让同一组移动语音状态规则保留双实现入口。复制一份 Android 文案会增加平台漂移，因此没有采用。

## Consequences

Android core 直接由 Go 返回移动语音状态和服务分类，不产生网络或本地状态副作用。移动语音配置、凭据和设备操作仍由各自宿主及 Rust 入口负责。

## Verification

Go 路由、服务层和 Android arm64 交叉编译测试覆盖默认 Go 响应、三个方法的逐方法 Rust 回退，以及 Android 真机定向运行。
