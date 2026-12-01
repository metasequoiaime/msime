# Agent Note: 词库同步本地应用忙重试迁到 Go

Status: implemented

## Problem

同步调度的网络失败退避已迁到 Go，但 Engine 忙导致远端改动暂时无法写入本机词库的重试序列仍只有 Rust 实现。迁移调度状态时若忽略它，会改变本地应用的重试节奏。

## Decision

`Schedule.RecordApplyDeferred` 使用 5 秒、30 秒、2 分钟、10 分钟序列并在最后一级保持，`ClearApplyRetry` 在应用成功后清空计数和时间。

## Alternatives considered

- **把 Engine 忙当作网络失败。** 会错误消耗网络退避和额度状态，因此没有采用。
- **固定一个较长重试间隔。** 无法保持 Rust 对短暂租约冲突的快速恢复语义，因此没有采用。

## Consequences

Go 调度状态具备独立的本地应用重试规则，网络额度和失败退避不会被 Engine 忙污染。Engine 租约本身和批量写入仍由 Rust/宿主负责。
