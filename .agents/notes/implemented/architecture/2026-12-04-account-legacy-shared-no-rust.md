# Agent Note: 账号旧目录共享请求无网络边界接入 Go

Status: implemented

## Problem

目录模式的非流式 `chat`、`chat_models` 和 `translate` 已由 Go 负责参数校验、共享会话选择和网络请求。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用相同的 Go 校验，最终会落到 Rust fallback。

## Decision

带目录会话、没有 `session_store`、操作为 `chat`、`chat_models` 或 `translate` 的无网络请求，先调用现有 `accountValidateSharedRequest`。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。聊天参数、模型目录 action 或释义超时非法时返回现有 Go 错误，不调用 Rust。网络可用时继续由 `accountSharedRequestCall` 完成共享令牌选择和请求。

流式 `account_chat_stream` 使用独立的 job 和取消协议，本片不改变它。

## Alternatives considered

- **继续让旧目录共享请求回退 Rust。** 会使已有 Go 的参数边界只覆盖当前目录。
- **无网络时跳过校验直接返回不可用。** 会让旧目录请求绕过聊天、释义和超时约束。
- **为每个操作复制一套校验。** 会造成三个共享请求与当前目录路径不一致，因此复用统一校验函数。

## Consequences

旧版本账号目录的三个非流式共享请求在无网络时由 Go 给出稳定错误，合法请求会接管旧登录会话但不发送网络请求。网络可用时的令牌优先级、账号一致性检查和响应形状保持不变。

移动端注入存储和流式对话仍使用各自现有边界。

## Verification

服务测试使用合成会话和 Rust recorder，分别覆盖 `chat`、`chat_models`、`translate` 的合法旧目录请求、旧文件移动、Rust 未调用，以及非法释义超时返回 `account_invalid`。
