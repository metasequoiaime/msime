# Agent Note: iOS 表情目录入口迁到 Go

Status: implemented

## Problem

本切片承接[Engine 表情目录查询接入 Go](2026-11-20-engine-emoji-catalog-go-route.md)的 Engine ABI 和 Go 适配器，只扩展 iOS 路由范围。

Go 已通过 Engine 适配器实现 `emoji_catalog_request` 的请求边界、目录查询和插件符号组分支，桌面已经使用 Go，iOS 仍通过 Rust dispatcher 调用。iOS 原生桥已经暴露同一个表情目录入口，继续保留 Rust 路由会让本地目录查询保留第二份宿主调用边界。

## Decision

iOS 将 `emoji_catalog_request` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`。Go 继续通过注入的 `EmojiCatalogEngine` 调用 Engine ABI，插件符号组使用现有 Go 目录读取逻辑。Android 保持 Rust 路由，保留 `MSIME_CORE_ROUTE=emoji_catalog_request=rust` 的逐方法回退。

## Alternatives considered

- 继续让 iOS 使用 Rust。这样改动最小，但 iOS 继续绕过已经接好的 Go Engine 适配器。
- 同时把 Android 切到 Go。Android 的表情面板仍有独立宿主生命周期，和本切片的 iOS 路由范围不同，放在另一个切片中验证。
- 在 Go 中直接读取 `msime-others.db`。这样会复制 Engine 的 SQLite schema、分页游标和资源版本边界。

## Consequences

- iOS 复用 Go 的表情目录请求边界和 Engine owner，异常时仍可按方法回退 Rust。
- iOS 的 `cgoTransport` 通过 `msime_client_emoji_catalog_request` 提供 `EmojiCatalogEngine`，所以默认 Go 路由会调用既有 Rust Engine，而不会因依赖未注入返回 `engine_unavailable`。
- 该切片不改变 Engine 资源数据库、插件目录格式或 Android 路由。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router`
- `GODEBUG=asyncpreemptoff=1 GOTOOLCHAIN=go1.27.4 go test -tags=ios ./core/router -run '^TestEmojiCatalogRouteUsesEngineAndCanRollBack$' -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
- `go test ./apps/settings-nsgo/internal/rust ./core/svc ./core/router`
- `go test -tags=ios ./apps/settings-nsgo/internal/rust -run TestDoesNotExist` 未完成链接，因本机未链接 iOS 的 `libmsime_host_api.a`，报告为缺少 `msime_client_*` 符号。
