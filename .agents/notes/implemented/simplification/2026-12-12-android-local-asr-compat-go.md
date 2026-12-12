# Agent Note: Android 本地语音移除无上下文 JNI 兼容入口

Status: implemented

## Problem

Android 本地语音识别的真实活动页和输入法入口都传入宿主 `Context`，但 `LocalAsrRecognizer` 仍保留无上下文 `recognize` 重载。该重载还让热词读取、热词纠错和数字规范化调用 `NativeClient`，使已经有 Go Core 路由的语音辅助逻辑暴露第二个 owner。

## Decision

本地语音识别只接受带 `Context` 的 `recognize` 入口，热词读取、热词纠错和数字规范化统一调用 Go Core。底层本地识别 JNI（运行库加载、音频会话和模型解码）保持不变，因为它们是 Android 本地语音 Engine 的实际能力边界。

## Alternatives considered

保留无上下文重载可以兼容旧的测试或外部调用，但仓库内没有调用方，继续保留会让热词协议在 Core 与 Rust 间分叉。把本地语音的底层 JNI 识别一并迁到 Go 会涉及动态库、录音线程和大模型生命周期，超出本片范围。

## Consequences

Android 本地语音的共享热词和文本规范化只由 Go Core 提供业务结果，Core 不可用时沿用既有空热词和原文回退。底层识别能力仍使用 JNI Rust/原生引擎。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
