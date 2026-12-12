# Agent Note: iOS 汉字词条预览入口迁到 Go

Status: implemented

## Problem

桌面已经通过 Go 的 `DictionaryHansEngine` 调用 Engine 汉字词条预览，iOS 个人词典桥仍经 Rust dispatcher 调用 `dictionary_hans_entries`。移动端因此保留了重复的 Rust 路由边界。

## Decision

iOS 将 `dictionary_hans_entries` 默认切换到 Go，路由范围扩展为 `darwin`、`linux`、`windows`、`ios`。Go 继续通过注入的 `DictionaryHansEngine` 调用既有 Engine ABI，Android 保持 Rust 路由。保留 `MSIME_CORE_ROUTE=dictionary_hans_entries=rust` 的逐方法回退。

## Alternatives considered

- 继续让 iOS 使用 Rust。这样改动最小，但 iOS 无法复用已有 Go 词条预览适配器。
- 同时把 Android 切到 Go。Android 的词典设置和资源生命周期不同，留给单独切片验证。
- 在 Go 中复制汉字词条解析和拼音规则。这样会让 Go 与 Engine 的规范化结果分叉。

## Consequences

- iOS 复用 Go 的请求边界、资源限制和 Engine 适配器，异常时仍可按方法回退 Rust。
- iOS 的 `cgoTransport` 通过 `msime_client_dictionary_hans_entries` 提供 `DictionaryHansEngine`，所以默认 Go 路由会调用既有 Rust Engine，而不会因依赖未注入返回 `engine_unavailable`。
- 本切片不改变词典数据、资源路径协议或 iOS Swift 调用方式。Android 路由后来由[Android 汉字读音查询改走 Go Core](2026-12-13-android-dictionary-hans-go-route.md)补齐。
- 本机未完成 iOS 宿主真机或模拟器验收。Go 的 iOS 标记定向路由测试作为本地覆盖，宿主验收需在具备对应环境时补跑。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router`
- `GODEBUG=asyncpreemptoff=1 GOTOOLCHAIN=go1.27.4 go test -tags=ios ./core/router -run '^TestIOSDictionaryHansRouteUsesGoAndCanRollBack$' -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
- `go test ./apps/settings-nsgo/internal/rust ./core/svc ./core/router`
- `go test -tags=ios ./apps/settings-nsgo/internal/rust -run TestDoesNotExist` 未完成链接，因本机未链接 iOS 的 `libmsime_host_api.a`，报告为缺少 `msime_client_*` 符号。
