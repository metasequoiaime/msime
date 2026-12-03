# Agent Note: iOS 释义缓存写入入口迁到 Go

Status: implemented

## Problem

Go 已有 `TranslationGlossSaver` 和桌面路由，iOS 的候选翻译学习写入仍通过 Rust dispatcher 调用 `translation_gloss_save`。移动端因此保留了重复的 Rust 路由边界。

## Decision

iOS 将 `translation_gloss_save` 默认切换到 Go，路由范围扩展为 `darwin`、`linux`、`windows`、`ios`。Go 继续通过注入的 `TranslationGlossSaver` 调用既有 Engine 适配器，Android 保持 Rust 路由。保留 `MSIME_CORE_ROUTE=translation_gloss_save=rust` 的逐方法回退。

## Alternatives considered

- 继续让 iOS 使用 Rust。这样改动最小，但移动端无法复用已有 Go 持久化适配器。
- 同时把 Android 切到 Go。Android 的释义缓存目录和宿主生命周期不同，留给单独切片验证。
- 在 Go 中复制释义数据库写入规则。这样会绕过 Engine 的目录锁和原子写入边界。

## Consequences

- iOS 复用 Go 的请求边界和 Engine 适配器，完整响应 envelope 保持不变，异常时仍可按方法回退 Rust。
- iOS 的 `cgoTransport` 通过 `msime_client_translation_gloss_save` 提供 `TranslationGlossSaver`，所以默认 Go 路由不会因依赖未注入而返回 `engine_unavailable`。目录租约和写入仍由 Rust Engine 持有。
- 本切片不改变释义缓存格式、目录租约、Android 路由或 iOS 宿主调用协议。
- 本机未完成 iOS 宿主真机或模拟器验收。Go 的 iOS 标记定向路由测试作为本地覆盖，宿主验收需在具备对应环境时补跑。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router`
- `GODEBUG=asyncpreemptoff=1 GOTOOLCHAIN=go1.27.4 go test -tags=ios ./core/router -run '^TestIOSTranslationGlossSaveRouteUsesGoAndCanRollBack$' -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
- `go test ./apps/settings-nsgo/internal/rust ./core/svc ./core/router`
- `go test -tags=ios ./apps/settings-nsgo/internal/rust -run TestDoesNotExist` 未完成链接，因本机未链接 iOS 的 `libmsime_host_api.a`，报告为缺少 `msime_client_call`、`msime_client_string_free` 和 `msime_client_translation_gloss_save` 符号。
