# Agent Note: 云同步入口不再回落 Rust

Status: implemented

## Problem

云同步的本地状态、迁移导入和部分设备动作已经由 Go 处理，但 `run`、`commit` 或目录会话形状异常时仍回落 Rust。这样同一份同步状态可能由两个实现处理，Engine 注入缺失也被隐藏。

## Decision

`cloud_sync` 的 `run` 和 `commit` 在缺少 `CloudSyncEngine` 时直接返回 `account_unavailable`。本地 `status`、`set_enabled`、`sign_out` 在目录会话校验失败时返回 `cloud_sync_invalid`，不再调用 Rust。网络同步仍由注入的 Go `CloudSyncEngine` 负责。

## Alternatives considered

保留 Rust fallback 可以兼容旧宿主的云同步实现，但会让同一状态目录在 Go 与 Rust 之间竞争，并掩盖 Engine 接线缺失。一次性迁移网络同步内部状态机超出本切片，因此先固定 Go 入口和错误边界。

## Consequences

云同步入口的本地操作和依赖缺失错误不再跨语言切换，Go 测试覆盖旧 Rust fallback 场景。完整网络同步仍要求 `CloudSyncEngine` 注入，缺少注入时明确返回不可用。

