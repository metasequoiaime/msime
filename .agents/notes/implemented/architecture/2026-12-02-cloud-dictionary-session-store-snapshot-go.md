# Agent Note: 云词库注入会话的快照文件路径迁到 Go

Status: implemented

## Problem

`cloud_dictionary` 的 `session_store` 普通动作已经由 Go 读取宿主会话并发送账号请求，但同一请求形状下的快照文件操作和快照队列操作仍在入口处整体回退 Rust。目录会话已有 Go 的流式下载、摘要校验、预览、恢复和队列编排实现，注入会话因此形成了不必要的双重 owner。

## Decision

带 `session_store` 的三个快照文件操作直接复用现有 Go 文件实现。Go 通过 `session_store` wire 原语构造账号会话，继续使用同一套快照文件暂存、NDJSON 校验、摘要绑定、账号代次检查、修订冲突和令牌刷新规则。带 `session_store` 的 `snapshot_preview`、`snapshot_enqueue`、`snapshot_status`、`snapshot_cancel` 在注入本地 `SnapshotProcessor` 和维护租约时也复用 Go 队列编排。缺少这些适配器时继续保留 Rust 回退。显式的 `MSIME_CORE_ROUTE=cloud_dictionary=rust` 仍可回退整条方法。

## Alternatives considered

- **继续让所有 `session_store` 快照操作走 Rust**。实现改动最小，但会让已有 Go 文件路径因会话来源不同而分叉，继续保留同一套下载和恢复业务的 Rust owner，因此没有采用。
- **把快照队列继续留在 Rust**。这样可以避免注入会话分支，但桌面已经具备 Go 的 Engine、维护租约和队列编排，继续回退会让同一个队列在会话来源变化时切换 owner，因此没有采用。

## Consequences

注入会话的备份、恢复文件操作和本地 Engine 可用时的快照队列现在与目录会话共用 Go 的文件及队列边界，Rust 不再接收这些正常请求。缺少本地 Engine 或维护租约的应用路径仍由 Rust 负责。新增回归覆盖 session_store 会话的备份、恢复预览、恢复确认和队列预览、入列，并确认没有调用 `cloud_dictionary` Rust fallback。

相关决定见[云词库会话存储请求迁到 Go](2026-12-01-cloud-dictionary-store-go.md)和[云词库账号包装字段接管](2026-11-30-cloud-dictionary-account-wrapper-go.md)。

## iOS 原生边界接线

iOS Go 路由在缺少本地快照队列适配器、需要完整宿主快照语义时，通过 `CloudDictionaryEngine` 调用 `msime_client_cloud_dictionary`。普通账号请求和已经由 Go 承载的文件操作仍留在 Go，只有明确的原生快照边界使用该 ABI。
