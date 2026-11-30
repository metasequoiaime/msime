# Agent Note: 自定义翻译请求描述符迁到 Go

Status: implemented

## Problem

`custom_translation_http_request` 校验自定义翻译端点、密钥、文本和语言，按 DeepL 官方或 DeepLX 兼容服务构造请求体与鉴权头。它不执行网络请求，但桌面仍由 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `custom_translation_http_request`，移动端继续由 Rust 处理。Go 复用安全端点、凭据和翻译文本规则，保留 DeepL Free/Pro 主机选择、目标语言变体、DeepLX Bearer 鉴权、请求体形状、超时和响应上限。

## Alternatives considered

让宿主自行判断 DeepL 地址会让 Free/Pro 密钥和请求格式在不同平台分叉，因此把官方端点识别与请求构造放在 provider。只迁移参数校验、继续从 Rust 构造请求不会迁移实际业务，因此不采用。

## Consequences

桌面 Go core 可以直接生成自定义翻译 HTTP 描述符，宿主仍负责网络收发和响应解析。请求只在内存中构造，测试使用合成端点和密钥，不联网。

## Verification

provider 测试覆盖 DeepL/DeepLX 请求形状、鉴权头和文本边界，svc 测试覆盖禁用配置与错误边界，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
