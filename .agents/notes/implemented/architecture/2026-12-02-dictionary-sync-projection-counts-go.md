# Agent Note: 词库同步状态投影计数迁到 Go

Status: implemented

## Problem

同步状态路由已经复用 Go 的记录解析和 LWW 规则，但仍在路由中自行汇总 live 词数、合并 outbox 和计算 pending apply。后续同步状态实现若重新计算，会再产生一套缺省记录和未加入状态的处理。

## Decision

`core/dictionary/sync.ProjectionCounts` 统一计算状态页的 live 词数和 pending apply。`applied == nil` 表示未加入同步，此时 pending apply 固定为零；已加入时对共享记录、outbox 和 applied 的并集逐项使用 `EffectiveLive`。

## Alternatives considered

- **继续在路由内联计数。** 改动最小，但状态投影和未来同步状态 API 会各自维护并集和缺省值语义，因此没有采用。
- **一次性迁移完整状态响应。** 还涉及设备身份、调度字段和文件 I/O，无法与纯计数规则独立验证，因此没有采用。

## Consequences

状态页计数由共享 Go 包统一计算，路由只负责读取文件和组装响应。设备身份、调度、Engine 应用和网络状态仍保持现有边界。
