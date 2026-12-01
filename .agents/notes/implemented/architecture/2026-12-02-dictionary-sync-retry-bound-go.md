# Agent Note: 词库同步重试时间边界迁到 Go

Status: implemented

## Problem

同步状态投影对限流错误使用了局部的重试时间截断，其他需人工处理的错误仍没有共享的最大退避边界。调度器迁到 Go 时若重新实现，会让持久化异常时间影响自动同步行为。

## Decision

`core/dictionary/sync.Schedule.RetryAtBounded` 按错误类型把重试时间限制在限流 30 分钟或人工处理错误 1 小时内，并使用饱和加法处理时间上限。`BudgetWaitUntil` 复用这一规则。

## Alternatives considered

- **继续只在状态投影中截断限流错误。** 能修当前显示，但调度执行仍会复制边界，因此没有采用。
- **接受持久化的任意未来重试时间。** 会让损坏或旧状态永久阻塞自动同步，和 Rust 的上限语义不一致，因此没有采用。

## Consequences

状态页和未来 Go 调度器共享重试时间上限，异常状态不会把自动同步锁在任意远期。具体失败次数退避和网络执行仍在 Rust。
