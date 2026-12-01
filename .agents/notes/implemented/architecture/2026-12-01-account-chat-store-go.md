# Agent Note: 流式对话会话存储请求迁到 Go

Status: implemented

## Problem

Go 已有流式对话的 SSE 解码、增量事件和请求取消登记，但 `session_store` 模式仍将整个 `account_chat_stream` 交给 Rust。移动 Go 设置宿主无法复用这条已完成的网络边界。

## Decision

`session_store` 模式由 Go 建立流式请求登记，通过 Go 的 `HostSessionStorage` 读取宿主会话，并用 `session_store` wire 原语访问宿主存储；匿名注册和刷新也复用 Go 的账号生命周期，再调用 Go `ChatStreamDetailed`。401 只在同一账号内通过 Go 会话刷新，用户 id 变化时取消结果。增量通过现有 Go job delta 事件发布，`account_chat_cancel` 继续支持 Rust 兼容回退。

## Alternatives considered

把 SSE 读取保留在 Rust、让 Go 只转发增量会继续保留双重流式解析和取消 owner，因此不采用。复制会话存储编解码到 Go 会越过 Rust 的宿主存储边界，只复用账号令牌桥接。

## Consequences

移动 Go 设置宿主的流式对话与目录模式共用 Go 网络、会话生命周期和 SSE 解析，Rust 只持有宿主 `session_store` 原语及直接原生 ABI 的兼容路径。取消登记和增量事件由 Go dispatcher 管理。

## Verification

合成 HTTPS SSE 测试确认 `session_store` 通过 `session_store` 原语读取宿主会话，不调用 `account_access_token` 或 Rust `account_chat_stream`。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、`pnpm run verify-notes` 和 `git diff --check`。
