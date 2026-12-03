# Agent Note: iOS 快照队列入口迁到 Go

Status: implemented

## Problem

Go 已实现 `snapshot_queue` 的快照队列操作校验和状态处理，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `snapshot_queue` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=snapshot_queue=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留快照队列入口的双重实现。一次性迁移其他快照入口会扩大持久化和引擎处理验证范围，因此本切片只迁移队列入口。

## Consequences

iOS 复用 Go 的快照队列逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSSnapshotQueueRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
