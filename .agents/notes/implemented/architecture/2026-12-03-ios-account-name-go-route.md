# Agent Note: iOS 账号昵称入口迁到 Go

Status: implemented

## Problem

Go 已实现 `account_name` 的昵称规范化和展示名计算，iOS 仍通过 Rust dispatcher 调用。该入口只依赖共享账号数据，不依赖 Android 宿主能力。

## Decision

iOS 将 `account_name` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=account_name=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让同一账号展示逻辑在移动平台分裂。一次性迁移其他账号入口会扩大认证和网络验证范围，因此本切片只迁移昵称展示入口。

## Consequences

iOS 复用 Go 的共享昵称规范化实现，其他账号认证和网络入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSAccountNameRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
