# Agent Note: iOS 快照版本入口迁到 Go

Status: implemented

## Problem

Go 已实现 `snapshot_version` 的选项校验和快照版本读取，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `snapshot_version` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=snapshot_version=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留快照版本入口的双重实现。一次性迁移其他快照入口会扩大持久化和引擎处理验证范围，因此本切片只迁移版本读取入口。

## Consequences

iOS 复用 Go 的快照版本逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSSnapshotVersionRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
