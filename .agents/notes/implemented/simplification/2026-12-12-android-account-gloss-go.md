# Agent Note: Android 账户释义移除 JNI Rust 回退

Status: implemented

## Problem

Android 带 `Context` 的账户释义请求已经有 Go Core 的 `account_gloss` 路由，但请求计划和响应解析在 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

真实 Android 路径只接受 Go Core 的完整信封。Core 不可用时抛出既有 `account_unavailable`。无上下文测试构造器仍保留 Rust 协议替身，供桌面 JVM 冒烟使用。

## Alternatives considered

保留回退会让同一网络请求的计划和响应解析在两个业务 owner 间切换。把网络传输和令牌刷新一并迁移超出本片，因此只收口 `account_gloss` 调用边界。

## Consequences

Android 账户释义真实业务统一由 Go Core 提供，Core 失联时不会继续用 JNI Rust 生成请求或解析响应。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
