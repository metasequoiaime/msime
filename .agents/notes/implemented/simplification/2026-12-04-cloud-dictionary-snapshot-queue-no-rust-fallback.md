# Agent Note: 云词库会话快照队列移除 Rust 回退

Status: implemented

## Problem

`cloud_dictionary` 的目录和 `session_store` 请求已经由 Go 识别快照队列动作，但缺少 `SnapshotProcessor` 和维护租约时仍把 `snapshot_preview`、`snapshot_enqueue` 转给 Rust。这样同一入口会因 Go 依赖是否接线而切换 owner，也掩盖宿主没有 Go 快照处理器的事实。

## Decision

目录和 `session_store` 的快照预览、入列在没有 Go 处理器时直接返回 `snapshot_unavailable`。已有 Go 状态、取消路径和完整处理器路径保持不变，显式 `CloudDictionaryEngine` 仍负责移动原生快照能力。

## Alternatives considered

- **继续回退 Rust。** 可以兼容旧宿主，但会让 Go 快照队列状态与 Rust 任务并存，取消和状态查询无法确认同一 owner，因此没有采用。
- **把完整快照处理器复制进入口。** 这会把 Engine 准备、维护租约和激活事务带入本切片，超出当前依赖边界，因此没有采用。

## Consequences

缺少 Go 快照处理器的目录和会话预览、入列请求稳定返回 `snapshot_unavailable`，不会调用 Rust。接入处理器后仍沿用现有 Go 队列事务，移动原生 Engine 路径不变。

## Verification

新增测试覆盖目录和 `session_store` 的 `snapshot_preview`、`snapshot_enqueue`，断言返回 `snapshot_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
