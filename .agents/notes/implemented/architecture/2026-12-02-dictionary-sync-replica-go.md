# Agent Note: 词库同步 Replica 状态迁到 Go

Status: implemented

## Problem

Go 包已有 LWW 单条记录规则，但共享 Replica 的设备确认、移除、墓碑回收和设备表上限仍只有 Rust。后续事件重放迁移时若重新维护这些状态，会出现设备确认和回收结果分歧。

## Decision

`core/dictionary/sync.Replica` 提供操作合并、设备 `Saw`/`Retire`、live/tombstone 计数和 `Collect` 回收。回收按 Rust 的 90 天设备活跃窗口、确认位置、10 万墓碑上限和 64 台设备上限执行。

## Alternatives considered

- **只迁移单条 LWW，不迁移 Replica。** 无法支撑后续事件重放和检查点状态，因此没有采用。
- **直接迁移完整加密日志重放。** 需要密钥、事件链和远端存储，范围过大，先拆出无网络 Replica 状态规则。

## Consequences

Go 侧具备可复用的共享状态容器，后续事件解析可以直接写入 Replica。加密日志、检查点、网络存储和 Engine 应用仍由 Rust/服务流程负责。
