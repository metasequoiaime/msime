# Agent Note: 账号对话和释义无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `chat`、`chat_models` 和 `translate` 已经由 Go 处理请求体、语言参数和共享账号令牌，但网络服务未注入时入口仍把它们交给 Rust。无网络环境下同一账号入口因此没有统一的 Go 校验边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `chat`、`chat_models` 与 `translate` 请求先复用 Go 的参数校验和请求体构造检查，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。网络可用时的账号选择、刷新、对话和释义响应保持不变。

## Alternatives considered

继续让无网络共享请求回退 Rust可以兼容旧宿主的内部网络实现，但会让对话和释义参数边界分裂。无网络时直接返回不可用而跳过校验，会让坏请求绕过 Go 已有的消息、模型和语言限制，因此没有采用。

## Consequences

桌面目录的非流式对话、模型目录和释义在网络服务缺失时得到稳定的 Go 错误，Rust 不再作为隐式网络后端。网络可用时的详细错误和共享令牌语义不变，流式对话和移动 `session_store` 仍保持原有边界。

## Verification

服务测试覆盖三种合法无网络请求，确认返回 `account_unavailable` 且 Rust caller 未被调用。现有 HTTPS 测试继续覆盖登录账号、匿名账号、释义响应和对话结果。
