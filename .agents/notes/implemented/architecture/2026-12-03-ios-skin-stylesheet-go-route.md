# Agent Note: iOS 皮肤工具栏样式表入口迁到 Go

Status: implemented

## Problem

Go 已实现 `skin_toolbar_stylesheet` 的皮肤目录和样式表读取，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `skin_toolbar_stylesheet` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=skin_toolbar_stylesheet=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留工具栏样式表入口的双重实现。一次性迁移工具栏图片入口会扩大资源读取验证范围，因此本切片只迁移样式表入口。

## Consequences

iOS 复用 Go 的工具栏样式表读取逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSSkinStylesheetRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
