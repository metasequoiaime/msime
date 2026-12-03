# Agent Note: iOS 词典条目校验入口迁到 Go

Status: implemented

## Problem

本切片承接[桌面词典条目校验迁移](2026-11-20-dictionary-validate-go-route.md)的 Go Engine 边界，只扩展 iOS 路由范围。

Go 已实现 `dictionary_validate` 的请求校验和 Engine 规范化，桌面已经使用 Go，iOS 仍通过 Rust dispatcher 调用。iOS 原生桥已经暴露同一个词典校验入口，继续保留 Rust 路由会让相同的条目校验在移动端保留第二份调用边界。

## Decision

iOS 将 `dictionary_validate` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`。Go 继续通过注入的 `DictionaryValidationEngine` 调用既有 Engine ABI，Android 保持 Rust 路由。保留 `MSIME_CORE_ROUTE=dictionary_validate=rust` 的逐方法回退。

## Alternatives considered

- 继续让 iOS 使用 Rust。这样改动最小，但 iOS 的词典校验继续绕过已经存在的 Go 路由。
- 同时把 Android 切到 Go。Android 的词典设置入口仍有独立的 Rust 资源和 Engine 生命周期约束，和本切片的 iOS 桥接范围不同，放在另一个迁移切片中更容易单独验证。
- 在 Go 中复制词典校验规则。这样会让拼音、五笔、英文和快捷短语的规范化结果与 Engine 分叉。

## Consequences

- iOS 的 `dictionary_validate` 复用 Go 的请求边界和 Engine 适配器，异常时仍可按方法回退 Rust。
- iOS 的 `cgoTransport` 通过 `msime_client_dictionary_validate` 提供 `DictionaryValidationEngine`，所以默认 Go 路由会调用既有 Rust Engine，而不会因依赖未注入返回 `engine_unavailable`。
- 该切片不改变个人词库落盘、词典同步或 Android 路由。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestDictionaryValidateUsesGoWithEngineAndRustWithout -count=1 -v`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router`
- `npm run verify-notes`
- `git diff --check`
- `go test ./apps/settings-nsgo/internal/rust ./core/svc ./core/router`
- `go test -tags=ios ./apps/settings-nsgo/internal/rust -run TestDoesNotExist` 未完成链接，因本机未链接 iOS 的 `libmsime_host_api.a`，报告为缺少 `msime_client_*` 符号。
