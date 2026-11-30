# Agent Note: 快照版本移除 Rust 回退

Status: implemented

## Problem

`snapshot_version` 已由 Go 调用 `SnapshotProcessor.PreviewLocalVersion`，但适配器未注入时仍把请求交给 Rust。这样会让 Go 核心无法暴露快照 Engine 的接线缺失，也让同一份版本预览依赖两套入口。

## Decision

Go 先处理 `snapshot_version` 的请求大小和 JSON 对象校验。缺少 `SnapshotProcessor` 或版本结果不符合 `version:generation:digest` 结构时返回 `snapshot version unavailable`，不调用 Rust。`snapshot_queue process` 在处理 Engine 准备、激活和队列事务时仍可回退 Rust，显式 `MSIME_CORE_ROUTE=snapshot_version=rust` 仍可整方法回退。此决定收窄了[快照队列入口迁到 Go 边界层](2026-11-20-snapshot-queue-go-boundary.md)中关于 `snapshot_version` 的旧过渡边界，队列本身的迁移边界保持不变。

## Alternatives considered

- **继续在适配器缺失时回退 Rust。** 可以兼容旧 settings-host，但会掩盖 `SnapshotProcessor` 的接线错误，因此没有采用。
- **把 `snapshot_queue process` 一并改为无回退。** 这会同时移除 Engine 准备、激活和队列事务的 Rust owner，超过版本预览的无状态边界，因此保留。

## Consequences

快照版本预览的依赖缺失会明确报告给调用方，Go 与 Rust 的正常路径不会因适配器注入状态而隐式切换。完整快照队列处理仍需后续迁移其 Engine 和本地事务语义。
