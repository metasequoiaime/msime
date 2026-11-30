# Agent Note: 快照队列状态发布接入 Go Engine 适配器

Status: implemented

## Problem

`snapshot_queue` 的 Go 边界已经能读空闲状态，但只要队列里存在排队或准备中的请求，`state` 就回退 Rust。桌面进程已经注入 `SnapshotProcessor`，其中包含与 `snapshot_version` 相同的本机版本预览能力，状态查询仍回退会让同一个队列入口在有无请求时使用两套所有者。

## Decision

当请求是 `state`、队列非空且存在 `SnapshotProcessor` 时，Go 使用 `PreviewLocalVersion` 计算并发布本机版本，然后读取或确认队列状态。`skip_when_idle` 的空队列继续只读，不计算版本、不发布文件。缺少 Engine 适配器时，有活动请求的 `state` 保留 Rust 回退。`process` 的 Engine 准备、激活和队列事务边界不变。

`options` 在活动状态路径上必须存在且不能是 `null`，预览失败映射为 `snapshot_unavailable`。为保持已有 Go 空闲查询契约，空队列带 `skip_when_idle` 时仍允许省略 `options`。

## Alternatives considered

- **继续让所有活动状态查询回退 Rust** — 可以避免调用 Engine 适配器，但桌面已经拥有版本预览能力，状态查询会保留一条不必要的 Rust 业务路径，因此没有采用。
- **同时迁移 `process` 的 Engine 激活事务** — 需要补齐资源清单、暂存代次、维护租约和激活回滚协议，超出状态发布边界，因此保留现有 Rust 回退。

## Consequences

- **收益**：桌面注入 Engine 时，活动队列的 `state` 查询和确认由 Go 完成版本发布与状态读取，空闲查询仍避免无意义的词库扫描。
- **代价与已知上限**：没有 `SnapshotProcessor` 的宿主继续依赖 Rust。完整快照处理和 Engine 激活尚未迁移。

## Verification

`go test ./core/svc -run SnapshotQueue -count=1` 覆盖活动队列版本发布、空闲短路、取消、Android 旧队列导入和完整 `process` 回退边界。
