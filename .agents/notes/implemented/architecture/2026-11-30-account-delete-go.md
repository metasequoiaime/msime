# Agent Note: 账号删除操作接入 Go

Status: implemented

## Problem

桌面目录模式的 `account` 已经由 Go 处理登录、注销和会话清理，但删除账号 `delete` 仍在 Rust。带 `legacy_directory` 的删除请求还会绕过已有的旧会话接管逻辑，导致账号删除保留两套会话生命周期实现。

## Decision

当请求使用目录会话、没有 `session_store`，且操作为 `delete` 时，Go 先严格校验空 action。请求带 `legacy_directory` 时先通过 `account.AdoptLegacyAccountSession` 按无覆盖规则接管旧目录会话，再调用现有 `account.Session.DeleteAccount`。该会话先用刷新锁读取并绑定当前账号，成功删除远端账号后清理本地会话，错误码沿用已有账号错误映射。

远端账号删除成功并清掉本地会话后，`delete` 和[详细删除](2026-11-30-account-delete-detailed-go.md)共用匿名语音样本清理。清理结果放在 `voice_samples` 中，清理失败时仍报告账号删除成功。旧 `delete` 的主账号请求继续使用普通错误映射。`session_store` 由 Rust 处理，`MSIME_CORE_ROUTE=account=rust` 可整方法回退。

## Alternatives considered

- **继续让 `delete` 走 Rust。** 可以保持改动最小，但会让桌面账号生命周期继续分裂在两套会话实现中。
- **同时迁移 `account_delete`。** 该入口有独立的详细失败合同，包含最近登录和重试信息，和旧 `delete` 的错误边界不同，放在本片会混淆两个公开契约。
- **为删除操作复制会话清理流程。** 会绕过 Go 会话的刷新锁、代次检查和失败时保留本地会话的语义，因此复用 `Session.DeleteAccount`。

## Consequences

旧 `delete` 的 Go 路由交回与 Rust 相同的成功结果。最初迁移直接返回 `null`，遗漏了 Rust 在删除账号后对匿名语音样本的清理。宿主会话存储的旧 `delete` 也已由 [宿主会话存储的旧账号注销迁到 Go](2026-12-02-account-delete-legacy-store-go.md) 补齐。

验证覆盖旧目录接管、账号删除和本地会话清理，以及匿名语音样本被限流时只在 `voice_samples` 返回失败和重试秒数。
