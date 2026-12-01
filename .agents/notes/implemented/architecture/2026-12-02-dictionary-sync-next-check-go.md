# Agent Note: 词库同步下一次调度时间迁到 Go

Status: implemented

## Problem

同步调度已经在 Go 侧分别具备 push、pull、额度、retry 和本地应用重试规则，但宿主下一次调用时间仍需在 Rust 中合并这些来源。若各宿主自行组合，会出现过早联网或延迟应用。

## Decision

`Schedule.NextCheckMS` 按 Rust 顺序合并定时 pull、retry_at、push due、额度 ready_at 和 deferred apply retry，并返回至少 1 秒的延迟。

## Alternatives considered

- **由宿主分别取最小时间。** 容易遗漏额度或 retry 边界，因此没有采用。
- **固定使用 pull 间隔。** 会忽略改词防抖和 Engine 忙重试，不能保持现有行为，因此没有采用。

## Consequences

Go 调度器可以生成与 Rust 一致的下一次唤醒时间，宿主只需按返回值设定定时器。实际定时器生命周期和同步执行仍在现有宿主/Rust 侧。
