# Agent Note: Android AI 服务目录移除 JNI Rust 回退

Status: implemented

## Problem

Android AI 服务目录已经优先调用 Go Core 的 `ai_provider_catalog`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.aiProviderCatalog`。设置页因此可能在两个 owner 之间切换公开服务预设。

## Decision

带 `Context` 的 AI 服务目录只接受 Go Core 的完整信封。Core 连接、协议或目录校验失败返回空列表，由页面沿用既有不可用处理。无 `Context` 的纯兼容入口继续使用旧 JNI 边界。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示服务，但会掩盖共享目录接线问题，并让预设字段与规则产生漂移。把 Android 服务目录和设置页面迁入 Go 会跨越原生页面输入边界，超出本片。

## Consequences

Android 真实 AI 服务目录只有 Go Core 一个业务 owner。Core 不可用时目录为空，用户现有配置不被改写，稍后可重试。

后续兼容入口收窄见[Android AI 设置兼容入口收窄](2026-12-12-android-ai-provider-compat-go.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
