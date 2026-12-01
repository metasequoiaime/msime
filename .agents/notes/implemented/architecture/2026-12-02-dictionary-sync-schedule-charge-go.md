# Agent Note: 词库同步调度计费规则迁到 Go

Status: implemented

## Problem

Go 状态投影只计算了预算等待时间，调度器的触发器到计费类型、滚动窗口剩余额度和一轮启动时间仍只有 Rust 规则。后续 Go 调度实现若重新推导，会在未加入同步设备和自动额度上产生分叉。

## Decision

`core/dictionary/sync` 提供触发器、计费类型、`ChargeOf`、`Schedule.Remaining` 和 `Schedule.ReadyAt`。`BudgetWaitUntil` 直接复用 `ReadyAt`，未加入同步或手动操作记用户额度，已加入的自动触发同时受总额度和自动额度限制。

## Alternatives considered

- **继续让预算等待函数单独计算额度。** 能满足状态页，但未来调度执行会复制同一计费边界，因此没有采用。
- **本片直接迁移完整计划、退避和网络执行。** 需要同步状态的更多持久字段和网络接口，无法与计费规则独立验证，因此没有采用。

## Consequences

状态页和后续 Go 调度器共享触发器与额度规则。防抖、失败退避、Engine 忙重试和网络执行仍保留在 Rust 调度器。
