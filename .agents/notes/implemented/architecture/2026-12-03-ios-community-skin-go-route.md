# Agent Note: iOS 社区皮肤安装入口迁到 Go

Status: implemented

## Problem

Go 已实现 `community_skin_install` 的路径、皮肤标识和安装请求校验，桌面和 Android 已经使用 Go，iOS 仍通过 Rust dispatcher 调用。

## Decision

iOS 将 `community_skin_install` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=community_skin_install=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留社区皮肤安装入口的双重实现。一次性迁移其他皮肤入口会扩大文件安装验证范围，因此本切片只迁移安装入口。

## Consequences

iOS 复用 Go 的社区皮肤安装逻辑，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSCommunitySkinInstallRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
