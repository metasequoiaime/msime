# Agent Note: 词库同步调度状态回拨修复迁到 Go

Status: implemented

## Problem

调度状态中的请求时间和 push/pull 时间可能来自系统回拨前。Rust 会把未来时间归到当前并保留窗口额度，Go 调度状态还没有同一套修复和请求计费写入规则。

## Decision

`Schedule.ReconcileTime` 将未来时间戳截到当前、移除完整窗口外请求、限制重试时间，并保留已消耗额度。`RecordRequests` 按用户或自动计费类型追加请求记录。

## Alternatives considered

- **时间回拨时清空请求记录。** 会错误恢复额度，突破滚动窗口限制，因此没有采用。
- **由宿主分别修正各个时间字段。** 多个宿主容易漏字段或采用不同窗口语义，因此没有采用。

## Consequences

Go 调度状态可以安全处理系统时钟回拨，并复现请求额度持久化语义。实际网络请求计数和状态保存仍由 Rust/宿主负责。
