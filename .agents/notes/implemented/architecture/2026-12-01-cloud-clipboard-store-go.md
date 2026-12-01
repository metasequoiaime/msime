# Agent Note: 云剪贴板会话存储直接操作迁到 Go

Status: implemented

## Problem

云剪贴板的目录模式已经由 Go 处理删除、开关、置顶、保留期和清空，但同样的 `session_store` 请求仍把这些不依赖 E2E 引擎的直接操作交给 Rust。移动设置宿主因此无法复用 Go 的 HTTP 校验和错误边界。

## Decision

`session_store` 模式的 `delete`、`set_enabled`、`pin`、`set_retention` 和 `clear` 通过 Go 的 `HostSessionStorage` 与 `session_store` wire 原语读取宿主会话，再调用现有账号客户端方法。列表、添加、设备和重置仍保留 Rust，因为它们还需要注入存储中的 E2E 密钥与引擎事务。

## Alternatives considered

把全部云剪贴板操作迁到 Go 会复制 E2E 密钥、设备批准和加密同步的宿主存储逻辑，超出直接 HTTP 操作的边界，因此不采用。继续让直接操作全部回 Rust 会保留已经完成的 Go 账号客户端实现，不能消除移动端与桌面端的分裂。

## Consequences

移动 Go 设置宿主的直接云剪贴板操作与桌面共用 Go 的会话生命周期、HTTP 请求和错误映射，E2E 相关操作仍由 Rust 保持原有存储与引擎所有权。直接调用原生 ABI 的旧宿主行为保持不变。

## Verification

`go test ./core/svc ./core/account`、`go test -race ./core/svc ./core/account`、`go vet ./core/svc ./core/account`、`pnpm run verify-notes` 和 `git diff --check` 作为提交门禁。合成 HTTPS 测试确认 session store 直接操作只调用 `session_store` 原语，不调用 `account_access_token` 或整个 Rust 云剪贴板入口。
