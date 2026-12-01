# Agent Note: 词库同步状态投影规则迁到 Go

Status: implemented

## Problem

同步状态投影仍在服务路由里决定哪些词库类别进入 WebDAV，以及如何把共享记录与本机待发送操作叠加成待应用状态。后续 Go 同步主流程若再实现一遍，会复制尚未同步的新世纪五笔边界和 LWW 缺省记录处理。

## Decision

`core/dictionary/sync` 提供同步类别判断和有效存在状态计算。路由解析 ledger 时复用 `IsSyncedKind`，计算 `pending_apply` 时复用 `EffectiveLive`，缺少共享记录时按本机待发送操作决定状态，已有记录时按 `(hlc, device, live)` 全序决定胜负。

## Alternatives considered

- **继续让路由保留类别和叠加逻辑。** 可以少改几行，但同步主流程迁到 Go 时会再次复制同一边界，因此没有采用。
- **此时直接迁移完整 Replica。** 需要同时处理设备确认、墓碑回收和日志序号，无法与本次纯状态投影规则独立验证，因此没有采用。

## Consequences

状态投影和后续 Go 同步实现共享类别与 LWW 缺省规则。设备表、墓碑回收、日志读写和 Engine 应用仍由 Rust 负责，迁移边界保持清晰。
