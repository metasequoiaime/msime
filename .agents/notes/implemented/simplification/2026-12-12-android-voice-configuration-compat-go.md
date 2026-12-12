# Agent Note: Android 语音配置兼容入口收窄

Status: implemented

## Problem

Android 语音配置的真实调用方都已通过带 `Context` 的 `mobile_voice_configuration` Go Core 路径读取共享解析，但 `VoiceConfiguration` 仍暴露无上下文 `read` 方法。它没有生产调用方，却继续让配置读取看起来可以绕过 Go Core。

## Decision

移除 `VoiceConfiguration.read(String, String)`，只保留带 `Context` 的真实读取入口和纯响应 `decode`。`decode` 内部尚未迁移的润色提示词解析继续使用既有 JNI 边界，本片不扩大到提示词路由。

## Alternatives considered

保留无上下文读取可以让旧兼容调用继续工作，但会保留无调用方的 Rust 配置 owner。把润色提示词解析一并迁到 Go 会改变另一条请求契约，超出本片的入口收窄范围。

## Consequences

Android 设置页、键盘和离线语音页只能通过带 `Context` 的 Go Core 读取配置，Core 不可用时沿用未配置结果。润色提示词的 JNI 依赖和底层导出仍保留，等待独立路由迁移。

## Verification

通过 `pnpm run verify-notes`、`git diff --check`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。Android 全量编译和设备验收仍受主线已有 Java 编译错误与本机未配置 `ANDROID_SDK_ROOT` 阻断。
