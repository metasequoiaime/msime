# Agent Note: iOS 账号释义入口迁到 Go

Status: implemented

## Problem

`account_gloss` 负责构造账号释义请求和解析响应，Go 已有完整的无状态实现，iOS 仍通过 Rust dispatcher 调用。iOS 与 Android、桌面因此没有共用同一条 Go 路由。

## Decision

iOS 将 `account_gloss` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`，并保留 `MSIME_CORE_ROUTE=account_gloss=rust` 的逐方法回退。Go 继续负责请求字段校验、服务端响应解析、错误码和重试等待值，HTTP、账号凭据与候选缓存仍由 iOS 宿主处理。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免路由表改动，但会保留同一无状态协议的双实现入口。把账号 HTTP 和凭据管理一并迁入 Go 会扩大到登录会话和宿主生命周期，本切片只迁移已有纯协议处理。

## Consequences

iOS 与桌面、Android 共用 Go 的账号释义请求和响应解析，发生问题时可按方法回退 Rust。入口不访问网络或账号存储，HarmonyOS 路由行为不变。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSAccountGlossRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
