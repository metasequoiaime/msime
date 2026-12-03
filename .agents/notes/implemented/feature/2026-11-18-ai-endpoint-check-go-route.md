# Agent Note: AI 接口地址校验迁到 Go

Status: implemented

## Problem

`ai_endpoint_check` 仍由 Rust provider endpoint 模块返回 origin、问题类型和设置页提示。仓库已有 Go 端点解析、WHATWG URL 适配和共享 AI endpoint cases，但设置进程仍依赖 Rust 业务 dispatcher。

## Decision

在 `core/providers/credentials` 暴露 `AIEndpointCheck`，复用已有 `validateAIEndpoint`、端点形状、局域网明文规则和 canonical origin 计算。`core/svc/ai_endpoint.go` 注册 wire 方法，保留 64 KiB 请求边界、`invalid`/`cleartext_public`/null 问题值和 Rust 提示文案。`ai_endpoint_check` 在 macOS、Linux、Windows、Android、iOS 和 HarmonyOS 默认路由到 Go，并保留逐方法 Rust 回退。iOS 与 HarmonyOS 复用同一个 Go handler，移动端桥继续通过现有 C/NAPI 方法传递请求。

## Alternatives considered

- **继续调用 Rust endpoint 模块**：可以避免重复接线，但 Go 设置进程仍无法拥有 AI 端点校验逻辑。
- **只复用 `translation_endpoint_issue` 的提示**：AI 端点允许局域网 `http://`，规则和 origin 契约不同，不能共享该结果类型。

## Verification

- credentials 测试继续通过共享 `shared/contracts/ai-endpoint/cases.json`，新增 origin、问题和提示 envelope 测试。
- svc 测试覆盖 Go 返回值和字段顺序。
- Router 入口测试覆盖六个平台的默认 Go 路由和 Rust 回退，iOS 与 HarmonyOS 另有构建标签回归。
- Go 1.27.3 下 credentials、svc、router race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

六个平台的设置宿主可由 Go 完成 AI 接口地址校验。AI 网络请求、模型拉取和凭据处理仍待后续迁移。

## Existing notes audit

检索 `ai_endpoint_check`、`validateAIEndpoint`、`ai-endpoint/cases.json` 和 endpoint origin 相关笔记，没有发现需要覆盖的旧决定或冲突提案。
