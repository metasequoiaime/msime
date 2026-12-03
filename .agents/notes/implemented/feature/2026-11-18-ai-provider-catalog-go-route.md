# Agent Note: AI 服务商目录迁到 Go

Status: implemented

## Problem

`ai_provider_catalog` 和 `parse_ai_response` 仍由 Rust provider 逻辑返回。前者只包含公开的 15 个服务商预设和 `uses_token` 投影，后者只解析有界 Chat Completions 候选，不需要网络、凭据或持久化，但设置进程仍依赖 Rust 业务 dispatcher。iOS 原生页已有同源静态目录，路由表仍未让 iOS 使用 Go。

## Decision

在 `core/providers/ai/catalog.go` 复刻共享预设顺序、ID、标题、端点、默认模型、模型建议、文档地址、桌面限制和 token 规则，并实现候选响应的代码块解析、上限、去重和文本校验。`core/svc/ai.go` 只注册 wire 方法并返回目录副本，macOS、Linux、Windows、Android 和 iOS 默认路由到 Go，HarmonyOS 继续 Rust。目录调用返回独立模型切片，避免调用方修改共享表。逐方法 Rust 回退继续有效。

## Alternatives considered

- **让 svc 直接返回硬编码 JSON**：可以少一个 provider 包，但会把共享预设和业务序列化边界混在 wire 层。
- **先迁 AI 请求或凭据，再迁目录和解析**：目录与解析都是无副作用的独立能力，先迁它们可以验证服务商数据和候选响应契约而不引入网络和凭据风险。

## Verification

- provider 测试覆盖 15 个预设、顺序、Ollama 的 token 例外和副本隔离。
- provider 测试覆盖目录、代码块候选、上限和去重。
- svc 测试覆盖目录和解析 envelope。
- Router 入口测试覆盖默认 Go 路由、15 项目录和 Rust 回退，解析方法由共享 Go fixture 注册。
- Go 1.27.3 下 provider、theme、svc、router race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面和 iOS 设置进程可由 Go 提供 AI 公开目录和候选响应解析。AI 请求、模型拉取、服务商切换和凭据处理仍待后续迁移，当前 Rust 网络路径保持不变。HarmonyOS 仍使用 Rust 目录入口。

## Existing notes audit

检索 `ai_provider_catalog`、`PROVIDERS`、`provider_catalog` 和 `uses_token` 相关笔记，没有发现需要覆盖的旧决定或冲突提案。
