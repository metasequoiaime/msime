# Agent Note: iOS 英文补全查询入口迁到 Go

Status: implemented

## Problem

桌面已经通过 Go 调用 Engine 的英文补全查询，iOS 原生桥仍经 Rust dispatcher 调用同一个 `english_completions_request`。这让移动端保留了不必要的 Rust 路由分支，也使 iOS 无法复用 Go 的请求边界和 Engine 适配器。

## Decision

iOS 将 `english_completions_request` 默认切换到 Go，路由范围扩展为 `darwin`、`linux`、`windows`、`ios`。Go 继续通过注入的 `EnglishCompletionsEngine` 调用既有 Engine ABI，Android 保持 Rust 路由。保留 `MSIME_CORE_ROUTE=english_completions_request=rust` 的逐方法回退。

## Alternatives considered

- 继续让 iOS 使用 Rust。这样改动最小，但 iOS 继续绕过已经存在的 Go 查询入口。
- 同时把 Android 切到 Go。Android 的英文候选入口仍有独立的宿主与 Engine 生命周期约束，和本切片的 iOS 桥接范围不同，留给单独迁移切片验证。
- 在 Go 中复制英文词库和纠错规则。这样会分叉 Engine 的词库缓存和结果规则，无法保证桌面、iOS 与其他宿主一致。

## Consequences

- iOS 复用 Go 的请求校验、响应信封和 Engine 适配器，异常时仍可按方法回退 Rust。
- iOS 的 `cgoTransport` 通过 `msime_client_english_completions_request` 提供 `EnglishCompletionsEngine`，所以默认 Go 路由会调用既有 Rust Engine，而不会因依赖未注入返回 `engine_unavailable`。
- 本切片不改变英文词库、候选排序、Android 路由或 iOS Swift 调用协议。
- 本机未完成 iOS 宿主真机或模拟器验收。Go 的 iOS 标记定向路由测试通过，完整 iOS 标记测试受本机 purego 的信号栈限制，需在 CI 或具备对应工具链的环境补跑。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router`
- `GODEBUG=asyncpreemptoff=1 GOTOOLCHAIN=go1.27.4 go test -tags=ios ./core/router -run '^TestIOSEnglishCompletionsRouteUsesGoAndCanRollBack$' -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
- `go test ./apps/settings-nsgo/internal/rust ./core/svc ./core/router`
- `go test -tags=ios ./apps/settings-nsgo/internal/rust -run TestDoesNotExist` 未完成链接，因本机未链接 iOS 的 `libmsime_host_api.a`，报告为缺少 `msime_client_*` 符号。
