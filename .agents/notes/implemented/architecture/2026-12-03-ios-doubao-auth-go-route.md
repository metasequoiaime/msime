# Agent Note: iOS 豆包认证头入口迁到 Go

Status: implemented

## Problem

Go 已实现 `doubao_auth_headers` 的认证模式校验和请求头生成，iOS 仍通过 Rust dispatcher 调用。Android 已使用 Go 入口，iOS 继续使用 Rust 会让共享认证逻辑分裂。

## Decision

iOS 将 `doubao_auth_headers` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=doubao_auth_headers=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让豆包认证头逻辑在移动平台使用两套实现。一次性迁移其他服务商认证入口会扩大范围，因此本切片只迁移该纯认证头入口。

## Consequences

iOS 复用 Go 的豆包认证头生成实现，其他网络入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSDoubaoAuthHeadersRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
