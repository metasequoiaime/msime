# Agent Note: 词库同步混合逻辑时钟迁到 Go

Status: implemented

## Problem

同步状态已经在 Go 侧解析 HLC，但时间戳推进、观察远端时间和时钟偏移提示仍只有 Rust 实现。后续 Go 同步主流程若重新实现，会在 53 位上限、回拨和溢出处理上产生分叉。

## Decision

`core/dictionary/sync.Clock` 按 Rust 的 HLC 规则提供 `Tick` 和 `Observe`。低 10 位保留为计数器，物理毫秒限制在 `2^43-1`，时间戳超过 `2^53-1` 时停止发出，远端时间领先本机超过一天时返回偏移提示但仍推进逻辑时钟。

## Alternatives considered

- **继续只在路由中校验 HLC 范围。** 能满足当前状态读取，但后续 Go 同步写入仍需复制时钟语义，因此没有采用。
- **直接迁移完整同步调度和事件发布。** 需要同时接入密钥、网盘和 Engine 租约，超出时钟规则的独立验证范围，因此没有采用。

## Consequences

Go 同步包具备可复用的时间戳生产和远端观察规则，且边界测试不依赖系统时钟。Rust 仍负责当前同步主流程的状态持久化、加密日志和 Engine 应用。
