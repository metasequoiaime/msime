# Agent Note: 词库同步防抖与计划规则迁到 Go

Status: implemented

## Problem

同步调度的额度和退避规则已在 Go，但本地改词后的防抖、最长等待、最小发送间隔和打开/定时拉取计划仍只有 Rust。迁移执行编排时若重新计算，会改变联网和发送时机。

## Decision

`Schedule.PushDue` 和 `Schedule.Plan` 复用 Rust 的 1 分钟防抖、10 分钟最长等待、5 分钟最小发送间隔、打开 1 分钟和定时 30 分钟拉取间隔。手动触发始终请求发送，自动触发同时受 retry_at 和额度限制。

## Alternatives considered

- **只迁移常量，不迁移计划计算。** 后续 Go 执行仍需复制多个时间边界，因此没有采用。
- **让每个宿主自行决定何时 push/pull。** 会让设置页、输入法后台和未来 Go 主流程产生不同联网节奏，因此没有采用。

## Consequences

Go 调度包可以在不接网络的情况下复现 push/pull 计划，现有 Rust 网络执行和宿主定时器仍不变。
