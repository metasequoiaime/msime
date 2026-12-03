# Agent Note: iOS 剪贴板历史移除入口迁到 Go

Status: implemented

## Problem

Go 已实现 `remove_clipboard_history` 的目录、偏好和条目校验及历史移除，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `remove_clipboard_history` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=remove_clipboard_history=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留剪贴板移除入口的双重实现。一次性迁移其他剪贴板能力会扩大文件状态验证范围，因此本切片只迁移移除入口。

## Consequences

iOS 复用 Go 的剪贴板历史移除逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSClipboardRemoveRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
