# Agent Note: 下载链接会话存储请求迁到 Go

Status: implemented

## Problem

账号 `download_link` 的 `session_store` 请求仍由 Rust 处理，目录模式已经使用 Go 账号客户端。移动宿主无法复用平台值校验、令牌认证和响应解析。

## Decision

`session_store` 模式的 `download_link` 由 Go 校验平台并调用账号客户端，Rust 只桥接 `account_access_token`。目录模式继续使用现有会话入口。

## Alternatives considered

继续把请求交给 Rust 会保留重复的 HTTP owner。通过文件会话复用目录模式会绕过宿主注入存储，因此采用令牌桥接。

## Consequences

移动宿主的下载链接请求与目录模式共享 Go 的平台校验、账号认证和响应映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 下载链接由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
