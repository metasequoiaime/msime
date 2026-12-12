# Agent Note: Android 账号令牌移除 JNI Rust 回退

Status: implemented

## Problem

Android 账号令牌获取已经有 Go Core 的 `account_access_token` 路由，但 Core 返回无效结果或连接失败时仍从 JNI Rust 获取令牌。

## Decision

带 `Context` 的令牌获取只接受 Go Core 的完整信封。Core 不可用时抛出既有 `account_unavailable`，不切换到 JNI Rust。底层兼容账号入口保持不变。

## Alternatives considered

保留回退会让同一账号会话在 Core 失联时由两个实现竞争读取和刷新令牌。把账号会话存储整体迁入本片会扩大边界，因此只收口令牌路由。

## Consequences

Android 真实账号令牌 owner 统一为 Go Core，Core 失败时调用方沿用账号不可用处理，不会使用另一份 Rust 会话状态。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
