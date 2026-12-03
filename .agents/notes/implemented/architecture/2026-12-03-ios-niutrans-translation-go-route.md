# Agent Note: iOS NiuTrans 翻译入口迁到 Go

Status: implemented

## Problem

Go 已实现 `niutrans_translation_http_request` 的配置校验、禁用状态短路和 NiuTrans 翻译 HTTP 适配，iOS 仍通过 Rust dispatcher 调用。Android 已使用 Go 入口，iOS 继续使用 Rust 会让移动平台实现分裂。

## Decision

iOS 将 `niutrans_translation_http_request` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=niutrans_translation_http_request=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让 NiuTrans 翻译入口在移动平台使用两套实现。一次性迁移其他翻译服务 HTTP 入口会扩大网络验证范围，因此本切片只迁移 NiuTrans 入口。

## Consequences

iOS 复用 Go 的 NiuTrans 翻译 HTTP 适配，其他网络入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSNiuTransTranslationHTTPRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
