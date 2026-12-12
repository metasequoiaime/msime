# Agent Note: Android 语音配置移除 JNI Rust 回退

Status: implemented

## Problem

Android 带 `Context` 的语音配置已经由 Go Core 的 `mobile_voice_configuration` 返回，但 Core 返回非信封或连接失败时仍回退到 JNI Rust 读取整份配置。

## Decision

带 `Context` 的真实配置读取只接受 Go Core 的完整信封。Core 不可用时返回未配置结果。无上下文兼容入口保持不变，润色提示词解析仍因没有对应 Go 路由保留现有入口。

## Alternatives considered

保留整份配置回退会让识别服务、润色和标点再次出现两个 owner。把尚未路由的提示词解析混入本片会扩大接口边界，因此单独保留。

## Consequences

Android 真实语音配置只有 Go Core 一个来源，Core 暂时不可用时不会使用旧 Rust 快照误发请求。

后续无上下文兼容入口收窄见[Android 语音配置兼容入口收窄](2026-12-12-android-voice-configuration-compat-go.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
