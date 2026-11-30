# Agent Note: 腾讯翻译请求描述符迁到 Go

Status: implemented

## Problem

`tencent_translation_http_request` 校验腾讯机器翻译凭据、批量候选和时间戳，生成带 TC3 签名的精确 UTF-8 请求体和 HTTP 描述符。它不执行网络请求，但桌面仍由 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `tencent_translation_http_request`，移动端继续由 Rust 处理。Go 复用翻译源文本、语言对、凭据和请求数量边界，按 UTC 日期生成 TC3 签名，保留地域默认值、请求体字节、请求头、超时、响应大小和批次计数。

## Alternatives considered

让宿主在 Go 外部重新拼接签名会让不同平台对同一凭据产生不同的规范请求和签名，因此把签名与请求体一起放入 provider。只切换路由并调用 Rust 不会迁移凭据校验和签名业务，因此不采用。

## Consequences

桌面 Go core 可以直接交给宿主一个已签名的腾讯翻译请求，宿主仍负责网络收发和响应解析。签名只在内存中生成，测试使用合成凭据和时间戳，不联网。

## Verification

provider 测试覆盖 TC3 描述符、精确请求体和参数边界，svc 测试覆盖禁用配置与错误边界，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
