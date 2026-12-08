# Agent Note: 快照队列原生 process 先经 Go 边界

Status: implemented

## Problem

`snapshot_queue` 已有 Go 的 process 编排和参数校验，但移动宿主注入 `SnapshotQueueEngine` 时会先把 `process` 原始请求交给原生 ABI。Go 的非法 staging 路径或缺少 options 因此绕过已存在的边界，注入两个处理器时 owner 也不稳定。

## Decision

Go 先解析并校验 `process` 的 staging 路径和 options。提供 `SnapshotProcessor` 时由 Go 处理完整 process，只有没有 Go 处理器时才调用 `SnapshotQueueEngine`。其他队列动作和 Engine 准备、激活协议保持不变。

## Alternatives considered

- 继续优先调用 `SnapshotQueueEngine`。实现改动小，但会让已具备 Go process 能力的宿主绕过 Go owner。
- 在 Go 中复制移动宿主的 native 回调协议。这样会复制 Engine 准备和激活边界，超出本切片范围。

## Consequences

合法 process 请求在 Go 处理器和原生处理器同时存在时稳定走 Go。非法 staging 路径或缺失 options 统一返回 `snapshot_invalid`，不会调用原生 Engine。没有 Go 处理器的移动宿主继续使用现有 native process ABI。

## Verification

- `go test ./core/svc -run 'TestSnapshotQueue(GoProcessorPrecedesNativeProcessEngine|NativeProcessInvalidShapeStopsBeforeEngine)' -count=1`
- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
