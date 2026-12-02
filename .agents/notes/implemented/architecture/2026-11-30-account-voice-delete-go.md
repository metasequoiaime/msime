# Agent Note: 匿名语音样本删除接入 Go

Status: implemented

## Problem

目录模式的 `voice_delete` 仍由 Rust 处理，匿名语音样本删除的 Go 客户端、匿名身份和会话逻辑已经由账号删除流程使用，但独立重试入口仍跨越 Rust。用户在账号删除或云端数据删除后需要单独重试语音样本时，无法通过 Go 核心完成这一步。

## Decision

目录模式的 `voice_delete` 由 Go 接管。Go 严格校验空 action，带 `legacy_directory` 时按账号入口原有约定接管旧登录会话。删除请求使用当前目录的 `anonymous-session.json` 和 `anonymous-account.json`。先用现有匿名令牌删除 `voice` 分区，服务端要求最近登录或令牌失效时用保存的匿名身份重新登录同一账号，再次删除并保存新匿名会话。

本机从未保存匿名身份和会话时按成功处理，不创建匿名账号也不联网。匿名请求和重新登录使用详细账号客户端，限流重试秒数、网络失败和服务端错误码通过原有 wire 错误形状返回。`session_store` 的匿名语音删除已由 [宿主会话存储的匿名语音删除迁到 Go](2026-12-02-account-voice-delete-store-go.md) 补齐，显式 `MSIME_CORE_ROUTE=account=rust` 回退保持 Rust owner。

## Alternatives considered

- **继续让独立语音删除走 Rust。** 能避免新增路由分支，但账号删除已经需要同一套 Go 语音清理，保留 Rust 会让重试入口继续维护另一套匿名会话行为。
- **登录账号存在时复用登录令牌。** 登录账号不持有语音贡献样本，使用它会删除错误的云端分区，因此始终只使用匿名会话。
- **没有匿名身份时自动注册再删除。** 这会把没有样本可删的本地状态变成联网和创建账号副作用，违反原有无身份直接成功的合同。

## Consequences

目录宿主可以在 Go 内完成独立的匿名语音样本清理和失败重试，移动宿主仍有 Rust 回退。无网络目录请求在没有匿名身份时由 Go 直接成功，有匿名身份时返回 `account_unavailable`，边界见[匿名语音删除无网络边界迁到 Go](./2026-12-01-account-voice-delete-no-network.md)。账号删除流程与独立语音删除共享详细请求、身份一致性确认和匿名会话替换规则。

验证覆盖匿名旧会话收到 `recent_login_required` 后重新登录并二次删除、带旧目录时接管登录会话且删除请求只使用匿名令牌、无匿名身份时不联网且不调用 Rust。
