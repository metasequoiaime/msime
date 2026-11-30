# Agent Note: 账号删除操作接入 Go

Status: implemented

## Problem

桌面目录模式的 `account` 已经由 Go 处理登录、注销和会话清理，但删除账号 `delete` 仍在 Rust。带 `legacy_directory` 的删除请求还会绕过已有的旧会话接管逻辑，导致账号删除保留两套会话生命周期实现。

## Decision

当请求使用目录会话、没有 `session_store`，且操作为 `delete` 时，Go 先严格校验空 action。请求带 `legacy_directory` 时先通过 `account.AdoptLegacyAccountSession` 按无覆盖规则接管旧目录会话，再调用现有 `account.Session.DeleteAccount`。该会话先用刷新锁读取并绑定当前账号，成功删除远端账号后清理本地会话，错误码沿用已有账号错误映射。

旧的 `delete` 操作保持现有账号错误语义。带 `session_store` 的移动宿主、`account_delete` 细节错误入口、`purpose` 扩展和其它未迁移操作继续由 Rust 处理。`MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让 `delete` 走 Rust。** 可以保持改动最小，但会让桌面账号生命周期继续分裂在两套会话实现中。
- **同时迁移 `account_delete`。** 该入口有独立的详细失败合同，包含最近登录和重试信息，和旧 `delete` 的错误边界不同，放在本片会混淆两个公开契约。
- **为删除操作复制会话清理流程。** 会绕过 Go 会话的刷新锁、代次检查和失败时保留本地会话的语义，因此复用 `Session.DeleteAccount`。

## Consequences

桌面账号删除和旧目录账号删除现在共享 Go 的远端删除、会话代次和本地清理流程。移动宿主和详细删除入口的 Rust owner 保持不变，后续迁移必须单独验证其存储与错误合同。

验证覆盖无旧目录删除、旧目录接管后删除、Bearer 令牌、远端 `DELETE /v1/users/me`、新旧会话文件清理以及 Rust caller 未被调用。

本篇关于 `account_delete` 仍由 Rust 处理的边界，已由[详细账号删除接入 Go](2026-11-30-account-delete-detailed-go.md)取代。本篇继续记录旧 `delete` 操作的迁移取舍。
