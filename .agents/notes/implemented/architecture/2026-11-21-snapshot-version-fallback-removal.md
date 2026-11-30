# Agent Note: 快照版本移除 Rust 回退

Status: implemented

## Problem

`snapshot_version` 已由 Go 调用 `SnapshotProcessor.PreviewLocalVersion`，但适配器未注入时仍把请求交给 Rust。这样会让 Go 核心无法暴露快照 Engine 的接线缺失，也让同一份版本预览依赖两套入口。

## Decision

Go 先处理 `snapshot_version` 的 1 MiB 请求上限和 JSON 对象校验。缺少 `SnapshotProcessor` 或版本结果不符合 `local-v1:<generation>:<digest>` 时返回 `snapshot version unavailable`。正常响应把队列标记拆成 `version`（64 个小写十六进制字符）和 `generation`（激活代次或 `legacy`）。桌面适配器选择版本来源的规则见 [Engine 词库状态修订号 ABI](2026-11-20-engine-dictionary-state-revision-abi.md)。

`snapshot_queue process` 仍调用适配器的快照准备和激活入口。显式 `MSIME_CORE_ROUTE=snapshot_version=rust` 可以选择整方法回退。此决定收窄了[快照队列入口迁到 Go 边界层](2026-11-20-snapshot-queue-go-boundary.md)中关于 `snapshot_version` 的旧过渡边界。

## Alternatives considered

- **继续在适配器缺失时回退 Rust。** 可以兼容旧 settings-host，但会掩盖 `SnapshotProcessor` 的接线错误，因此没有采用。
- **把 `snapshot_queue process` 一并改为无回退。** 这会同时移除 Engine 准备、激活和队列事务的 Rust owner，超过版本预览的无状态边界，因此保留。

## Consequences

快照版本预览的依赖缺失会明确报告给调用方，Go 与 Rust 的正常路径不会因适配器注入状态而隐式切换。完整快照队列处理仍需后续迁移其 Engine 和本地事务语义。
