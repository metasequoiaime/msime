# Agent Note: 账号共享请求宿主会话存储迁到 Go

Status: implemented

## Problem

`account` 的 `chat`、`chat_models` 和 `translate` 已有目录会话的 Go 实现，但带 `session_store` 的移动入口仍在主路由末尾回退 Rust。移动设置宿主因此不能复用 Go 的请求校验、共享令牌刷新和响应解析。

## Decision

三个 `session_store` 操作通过 `HostSessionStorage` 读取实名和匿名会话，复用 Go 的 `WithSharedAccessToken`。请求参数先经过与目录入口相同的校验。对话和模型目录返回前核对当前会话的用户 id，释义沿用共享令牌选择和请求超时。Rust 只提供宿主 `session_store` 的 wire 原语，整个账号请求不再调用 Rust `account` 入口。

## Alternatives considered

- **继续让移动入口调用 Rust。** 保持现有分发最省改动，但移动与目录入口继续使用两套请求和错误边界。
- **复制一套移动专用 HTTP 客户端。** 可以绕过主入口改动，但会重复 Go 已有的请求体、令牌刷新和响应校验，后续容易产生协议差异。

## Consequences

移动宿主的非流式对话、模型目录和释义与目录模式共享 Go 账号网络实现。宿主安全存储读写仍由 Rust `session_store` 原语完成，其他尚未迁移的账号动作保持原有路由。

新增合成 HTTPS 测试覆盖三个 `session_store` 操作的请求体、响应形状和 Rust 调用边界。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc ./core/account`、`pnpm run verify-notes` 和 `git diff --check`。
