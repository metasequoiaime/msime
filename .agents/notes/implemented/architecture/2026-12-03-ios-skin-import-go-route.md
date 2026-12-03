# Agent Note: iOS 皮肤导入入口迁到 Go

Status: implemented

## Problem

Go 已实现 `skin_import` 的源目录和目标目录校验及皮肤导入，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `skin_import` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=skin_import=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留皮肤导入入口的双重实现。一次性迁移其他皮肤入口会扩大目录操作验证范围，因此本切片只迁移导入入口。

## Consequences

iOS 复用 Go 的皮肤导入逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSSkinImportRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
