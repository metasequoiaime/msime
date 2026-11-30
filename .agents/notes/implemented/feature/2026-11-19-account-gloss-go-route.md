# Agent Note: 账号释义协议迁到 Go

Status: implemented

## Problem

`account_gloss` 是按键宿主使用的无状态账号释义协议入口，负责构造 `/v1/translate` 请求体或解析 HTTP 响应，却仍由 Rust host-api 提供。

## Decision

Go 复刻请求批量上限、文本和语言校验、语言大写、请求体大小限制、响应 `code/data` 结构、逐项空值化、4096 字节可用译文上限、HTTP 错误映射和 `retry_after_seconds`。入口不持有账号会话、不发网络请求，只返回协议数据。macOS、Linux、Windows、Android 默认走 Go，逐方法 Rust 回退保留。

## Alternatives considered

把账号会话和 HTTP 客户端一并迁移会扩大到令牌、刷新代次和网络连接池，改变本切片的无状态边界。继续让 Rust 处理协议虽能减少重复代码，却无法让 Windows/Linux 按键宿主的账号释义边界进入共享 Go 核心。

## Consequences

宿主可以通过 Go 生成相同的请求体和解析结果，真正的账号认证与网络请求仍由各宿主现有路径负责。后续迁移账号会话时必须继续复用协议错误码和响应限额。

## Verification

- `go test ./core/...`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account/... ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
