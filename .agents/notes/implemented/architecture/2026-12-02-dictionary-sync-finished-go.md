# Agent Note: 词库同步完成状态迁到 Go

Status: implemented

## Problem

调度状态的失败退避、成功时间、最近 push/pull 和本地应用延迟虽然分别已有规则，但成功完成后的组合更新仍只有 Rust。Go 执行流程若分别更新字段，容易遗留错误或 dirty 状态。

## Decision

`Schedule.RecordSuccess` 按 Rust 语义在网络成功时清除失败退避、更新 pull/success 时间和错误码，并在发布事件后更新 push 时间、清除 dirty 起点。网络未发生时只处理本地应用延迟或清理忙重试。

## Alternatives considered

- **让调用方逐字段更新状态。** 会让网络成功和本地延迟的组合语义分散到多个宿主，因此没有采用。
- **成功时无条件清除所有状态。** 会丢失未完成本地应用的忙重试，因此没有采用。

## Consequences

Go 调度状态拥有可复用的完成状态转移规则，网络成功和本地应用延迟边界清晰。实际同步报告和状态持久化仍由 Rust/宿主负责。
