# Agent Note: iOS 跨词空格策略入口迁到 Go

Status: implemented

## Problem

Go 已实现 `cross_commit_spacing` 的输入方案、应用和上下文判断及跨词边界计算，iOS 仍通过 Rust dispatcher 调用。该入口是纯策略计算，不依赖桌面宿主。

## Decision

iOS 将 `cross_commit_spacing` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=cross_commit_spacing=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让跨词空格策略在移动平台分裂。一次性迁移其他输入策略入口会扩大行为范围，因此本切片只迁移该策略入口。

## Consequences

iOS 复用 Go 的跨词空格计算实现，其他输入策略行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSCrossCommitSpacingRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
