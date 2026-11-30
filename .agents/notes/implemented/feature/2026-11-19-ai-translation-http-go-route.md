# Agent Note: AI 翻译请求描述符迁到 Go

Status: implemented

## Problem

`ai_translation_http_request` 校验候选翻译输入和 AI 设置，构造固定提示词的 Chat Completions 请求，并附带来源端点对应的凭据。它不执行网络请求，但桌面仍经 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `ai_translation_http_request`，移动端继续由 Rust 处理。Go 复用 AI 候选请求的端点、凭据和描述符边界，保留翻译源文本、语言对、固定翻译提示词、DeepSeek/豆包 Seed 禁用思考、请求体 64 KiB、连接超时和响应大小限制。

## Alternatives considered

只复用 AI 候选的可变提示词会让用户自定义联想提示词改变翻译响应形状，因此使用固定翻译提示词。只按服务商标签选择思考字段会错过自定义端点的实际归属，因此豆包 Seed 继续按端点和模型判断，DeepSeek 翻译保持 Rust 的服务商标签规则。

## Consequences

桌面 Go core 可以独立构造 AI 翻译 HTTP 描述符，宿主仍负责网络和响应解析。请求只在内存中构造，测试使用合成文本、端点和令牌，不联网；AI 翻译响应解析仍由已有 Go 路由处理。

## Verification

provider 测试覆盖固定提示词、温度、思考字段和非法文本，svc 测试覆盖文档边界，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
