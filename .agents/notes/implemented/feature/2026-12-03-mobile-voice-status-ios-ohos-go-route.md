# Agent Note: iOS 与 HarmonyOS 移动语音状态路由到 Go

Status: implemented

## Problem

`mobile_voice_status`、`mobile_voice_polish_status` 和 `mobile_voice_policy` 的共享 Go 处理器已经覆盖桌面和 Android，但 iOS 与 HarmonyOS 仍由 Rust dispatcher 处理。三个入口只根据宿主传入的字符串和布尔事实计算状态，不访问设备、凭据、文件或网络。

## Decision

三个移动语音状态入口在六个平台统一默认路由到 Go，继续复用 `core/providers/voice/status.go` 的状态规则和 `core/svc/voice_status.go` 的参数校验。每个入口仍可通过 `MSIME_CORE_ROUTE=<method>=rust` 独立回退到 Rust。此决定补充并取代[Android 移动语音状态路由笔记](2026-11-19-android-mobile-voice-status-go-routes.md)中「iOS 保留 Rust」的范围限制，纯规则实现的来源和响应契约不变。

## Alternatives considered

继续让 iOS 与 HarmonyOS 走 Rust 可以避免移动端路由表变化，但会让同一组无副作用的状态规则保留两条实现入口。复制平台专用的状态文案会使 iOS、HarmonyOS、Android 和桌面发生漂移，因此没有采用。

## Consequences

iOS 与 HarmonyOS 的设置宿主可以直接使用 Go 返回移动语音状态和服务分类，三个入口的回退开关仍按方法独立生效。移动语音配置、凭据、设备能力和本地模型操作继续由各自宿主及 Rust 入口负责。

## Verification

路由表生成检查、桌面 Go 测试、iOS/HarmonyOS 构建标签下的路由回归测试和 `git diff --check` 覆盖默认 Go 响应与逐方法 Rust 回退。受本机磁盘空间限制，移动交叉构建和真机验收未在本地执行。
