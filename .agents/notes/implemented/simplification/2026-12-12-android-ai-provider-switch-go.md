# Agent Note: Android AI 服务切换移除 JNI Rust 回退

Status: implemented

## Problem

Android AI 服务切换已经优先调用 Go Core 的 `ai_provider_update`，但 Core 连接失败或返回非信封时仍递归调用无上下文的 `NativeClient.aiProviderUpdate`。真实宿主因此可能绕过 Core 的字段和凭据槽位规则。

## Decision

带 `Context` 的 AI 服务切换只接受 Go Core 的完整信封。Core 连接、协议或业务失败统一抛出既有 `ai_settings_invalid`，不修改待保存文档，也不调用 JNI Rust。无 `Context` 的兼容入口保持旧边界。

## Alternatives considered

保留回退可以在 Core 暂时不可用时继续切换，但会让 Android 设置页静默切换到另一套字段策略。把凭据槽位和设置提交全部迁入 Go 会跨越原生页面的敏感字段边界，超出本片。

## Consequences

Android 真实 AI 服务切换只有 Go Core 一个业务 owner。Core 不可用时现有配置保持不变，调用方沿用错误处理并允许重试。

后续兼容入口收窄见[Android AI 设置兼容入口收窄](2026-12-12-android-ai-provider-compat-go.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
