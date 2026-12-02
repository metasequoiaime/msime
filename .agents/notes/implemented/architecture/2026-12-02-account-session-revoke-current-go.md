# Agent Note: 账号会话存储的当前设备撤销迁到 Go

Status: implemented

## Problem

`session_store` 模式的 `account.session_revoke` 已经由 Go 查询设备并处理非当前设备撤销，但当前设备仍回退到 Rust。这样同一条 Go 会话路径在判断出当前设备后无法复用已有的 `Session.Forget`，Rust 继续持有本地退出事务。

## Decision

Go 在确认目标设备是当前设备后调用已注入会话的 `Forget`，清理本地登录会话并返回 `signed_out: true`。非当前设备继续由 Go 发起远端撤销并返回 `signed_out: false`。`session_store` 原语仍由宿主提供，未迁移的账号操作和显式 Rust 回退保持原有边界。本笔记补充并取代 [账号设备撤销会话存储请求迁到 Go](2026-12-01-account-session-revoke-store-go.md) 中“当前设备继续交给 Rust”的事实。

## Alternatives considered

继续把当前设备交给 Rust 可以避免修改退出边界，但会让已具备会话存储能力的 Go 路径保留不必要的语言切换。直接删除本地会话文件会绕过 `Session.Forget` 的代次和清理逻辑，因此采用已有会话方法完成退出。

## Consequences

目录账号的 `session_store` 撤销请求由 Go 统一完成设备判断、远端撤销和当前设备退出。当前设备退出仍通过同一会话存储和生命周期逻辑完成，Rust 不再承载这条迁移后的动作。

## Verification

新增合成 HTTPS 测试确认当前设备撤销调用 Go 的会话退出、返回 `signed_out: true`，且只调用 `session_store` Rust 原语。运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
