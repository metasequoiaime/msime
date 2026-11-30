# Agent Note: AI 候选请求描述符迁到 Go

Status: implemented

## Problem

`ai_http_request` 校验 AI 候选请求和设置，按端点来源选择凭据，构造 Chat Completions 请求体，并决定厂商思考参数、超时和响应上限。它不执行网络请求，但桌面仍由 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `ai_http_request`，移动端继续由 Rust 处理。Go 复用现有 AI 服务商目录、AI 端点校验、偏好类型和 serde 兼容 JSON，保留拼音/英文输入边界、候选数量与配置一致性、来源端点凭据、Ollama 无令牌、DeepSeek 与豆包 Seed 思考字段、请求体 64 KiB 上限、连接超时、普通/思考超时和响应大小限制。

## Alternatives considered

只切换路由并从 Go 调 Rust 不会迁移请求校验、凭据来源和厂商请求体规则，因此不采用。按服务商标签而不是实际端点选择思考字段会让自定义端点错误地收到厂商专属参数，因此继续以端点归属为准，并在没有可解析端点时才使用服务商标签。

## Consequences

桌面 Go core 可以独立构造带凭据的 AI 候选 HTTP 描述符，宿主仍负责网络、取消和响应解析。描述符只在内存中生成，测试使用合成端点和令牌，不联网；AI 模型目录、AI 测试和 AI 翻译描述符仍由 Rust 处理。

## Verification

provider 测试覆盖来源令牌、英文/拼音请求、Ollama、DeepSeek 思考和非法请求，svc 测试复用真实 wire 入口，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
