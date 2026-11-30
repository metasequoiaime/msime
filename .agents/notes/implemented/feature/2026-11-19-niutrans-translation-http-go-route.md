# Agent Note: 小牛翻译请求描述符迁到 Go

Status: implemented

## Problem

`niutrans_translation_http_request` 校验小牛翻译凭据、语言和候选文本，按签名规则生成 URL 表单请求体和 MD5 鉴权。它不执行网络请求，但桌面仍由 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `niutrans_translation_http_request`，移动端继续由 Rust 处理。Go 复用翻译文本、语言对和凭据校验，保留原始签名字段顺序、百分号编码、请求体字节、超时和响应上限。

## Alternatives considered

使用标准表单编码会把空格写成 `+`，与签名所依据的 Rust 百分号编码不一致，因此使用与共享规则相同的 RFC 3986 字节编码。只切换路由并调用 Rust 不会迁移凭据校验和鉴权业务，因此不采用。

## Consequences

桌面 Go core 可以直接生成小牛翻译请求描述符，宿主仍负责网络收发和响应解析。签名只在内存中生成，测试使用合成凭据和时间戳，不联网。

## Verification

provider 测试覆盖 MD5 签名、百分号编码和文本边界，svc 测试覆盖禁用配置与错误边界，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
