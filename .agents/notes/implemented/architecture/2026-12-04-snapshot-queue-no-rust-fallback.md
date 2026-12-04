# Agent Note: 快照队列入口不再回落 Rust

Status: implemented

## Problem

快照队列的取消、Android v1 导入、排队和状态读取已经由 Go 处理，但状态读取缺少版本读取器或未知处理器时仍会把请求交给 Rust。这样同一个队列目录可能由两个实现交替读取和写入。

## Decision

`snapshot_queue` 对 Go 已识别但缺少所需处理器的请求直接返回 `snapshot_unavailable`。状态、取消、导入和排队继续使用现有 Go 实现，处理器存在时仍走注入的 `SnapshotProcessor` 或 `SnapshotQueueEngine`。入口不再调用 Rust caller。

## Alternatives considered

保留 Rust fallback 可以让旧宿主继续处理缺少 Go 依赖的状态请求，但会隐藏 Engine owner 未接线的问题，并使同一快照状态文件由两套实现解释。把所有处理器逻辑一次性复制到队列层会扩大范围，因此先固定入口 owner 和错误边界。

## Consequences

快照队列请求不会因依赖缺失跨语言改变状态，Go 测试覆盖缺少处理器时的明确错误。完整快照处理仍依赖 `SnapshotProcessor` 或 `SnapshotQueueEngine` 注入，缺少注入时由 Go 明确报告不可用。

