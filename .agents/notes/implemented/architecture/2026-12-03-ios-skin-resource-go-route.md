# Agent Note: iOS 皮肤资源读取入口迁到 Go

Status: implemented

## Problem

Go 已实现 `skin_resource` 的目录、资源标识和资源类型校验及读取，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `skin_resource` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=skin_resource=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留皮肤资源读取入口的双重实现。一次性迁移皮肤样式表入口会扩大资源读取验证范围，因此本切片只迁移资源读取入口。

## Consequences

iOS 复用 Go 的皮肤资源读取逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSSkinResourceRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
