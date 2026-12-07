# Agent Note: 删除账号释义的 iOS Rust 原生回退

Status: implemented

## Problem

`account_gloss` 的无状态请求构造和响应解析已经由 Go 共享服务覆盖，iOS 设置应用仍注入 `msime_client_account_gloss`，让同一个 Go 路由在 iOS 上绕过 Go 并继续依赖 Rust。此前为接通键盘扩展而保留的宿主适配见[ iOS 账号释义经 Go 接通原生边界](../architecture/2026-12-04-ios-account-gloss-native-boundary-go.md)。

## Decision

`account_gloss` 默认始终由 Go 处理。移除 `AccountGlossEngine` 依赖、iOS cgo 适配和设置 transport 的注入字段。路由仍保留显式 `account_gloss=rust` 回退机制，键盘扩展直接使用的独立 Swift ABI 不在本切片范围内。

## Alternatives considered

继续注入 iOS 原生适配可以让设置应用与键盘扩展共享 Rust 校验，但会使 NSGo 的默认业务边界继续依赖 Rust。把键盘扩展的 Swift 请求一起迁到 Go 会跨越扩展进程的会话和链接边界，超出本切片的共享设置核心范围。

## Consequences

iOS、桌面和 Android 的设置服务共用 Go 的请求字段校验、翻译请求构造、响应解析和错误码。显式回退配置仍可用于回滚。键盘扩展的独立 Swift 入口继续按原有宿主协议工作。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`go generate ./core/router`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。
