# Agent Note: Android 语音服务策略移除 JNI Rust 回退

Status: implemented

## Problem

Android 语音服务的网络策略查询在 Go Core 返回无效结果或连接失败时仍调用 JNI Rust 策略，导致设置页可能读取另一份服务规则。

## Decision

带 `Context` 的 `mobile_voice_policy` 只接受 Go Core 的完整信封。Core 不可用时返回空结果，由现有严格字段解析安全地按关闭处理。无上下文兼容入口不在本片修改。

## Alternatives considered

保留 JNI 回退能短暂维持旧行为，但会继续让服务策略存在两个 owner。迁移 Android 语音宿主逻辑超出这条纯策略读取切片。

## Consequences

Android 语音服务网络和旧版鉴权策略统一由 Go Core 决定，Core 不可用时不会猜测为需要联网或旧版鉴权。

后续兼容入口收窄见[Android 语音策略兼容入口收窄](2026-12-12-android-voice-policy-compat-go.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
