# Agent Note: 将命名词库同步迁到 Go

Status: implemented

## Problem

命名词库的集合读写、导入和排队操作已经由 Go 维护，但 `synchronize` 仍整体进入 Rust。这个动作只需要集合 outbox、个人词典队列、Engine 编辑和维护租约，继续保留 Rust 会让同一份 `DictionaryCollections` 状态在普通操作和同步操作之间切换 owner。

## Decision

Go 接管 `synchronize` 的 `budget_millis` 校验和默认 2 秒预算。每一轮先用现有集合 `Flush` 将集合 outbox 纳入个人词典队列，再在维护租约内调用个人词典队列同步和 Engine 编辑，按预算重复处理直到 pending 清空或没有进展。返回累计的 `applied_count`、`sent`、pending、失败数和快照错误，复用个人词典与集合现有错误码。没有 Go Engine 或维护租约时返回 `dictionary access unavailable`，不回退 Rust。

## Alternatives considered

- **继续把 `synchronize` 交给 Rust。** 可以保留原有批处理，但会让已迁移的集合 outbox 继续由第二个 owner 读取和写回，因此没有采用。
- **只调用集合 `Flush`，把个人词典队列留到下一次同步。** 这样本次成功响应会留下未应用请求，和同步动作的完成语义不一致，因此在同一预算内继续跑个人词典队列。
- **没有 Engine 时把集合 outbox 标记为已同步。** 这会丢失用户词条，不能伪造成功，所以直接报告本地词库不可用。

## Consequences

命名词库同步请求现在由 Go 持有集合和个人词典状态事务，正常请求不再调用 Rust。批处理使用现有个人词典维护租约和 Engine 接口，超时或没有进展时返回已累计的进度，后续调用可以继续处理剩余队列。显式整方法 Rust 路由仍可用于回退。
