# Agent Note: iOS 候选文字颜色入口迁到 Go

Status: implemented

## Problem

Go 已实现 `candidate_color_update` 的候选色解析和皮肤重置计算，iOS 仍通过 Rust dispatcher 调用。该入口是纯策略计算，不依赖桌面宿主。

## Decision

iOS 将 `candidate_color_update` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=candidate_color_update=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让候选色策略在移动平台分裂。一次性迁移其他候选区入口会扩大行为范围，因此本切片只迁移候选色计算入口。

## Consequences

iOS 复用 Go 的候选色计算实现，其他候选区和皮肤入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSCandidateColorRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
