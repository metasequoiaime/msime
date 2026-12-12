# Agent Note: Android 语音服务目录移除 JNI Rust 回退

Status: implemented

## Problem

Android 语音服务目录已经由 Go Core 提供，但 Core 返回非信封时仍从 `NativeClient.voiceProviderCatalog` 读取 Rust 目录，造成服务列表可能来自不同业务 owner。

## Decision

带 `Context` 的语音服务目录只接受 Go Core 的完整信封。Core 不可用或协议无效时返回不可用快照，不猜测服务和接口。无上下文的兼容入口保持不变。

## Alternatives considered

保留 JNI 回退能在 Core 暂时不可用时继续显示服务，但会隐藏迁移边界和配置来源差异。把 Android 语音宿主能力一并迁入 Go 会跨越宿主生命周期，超出本片。

## Consequences

Android 设置页和语音入口看到的真实服务目录只有 Go Core 一个来源。Core 不可用时不提供不完整或旧目录。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
