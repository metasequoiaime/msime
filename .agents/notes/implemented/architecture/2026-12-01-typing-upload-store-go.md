# Agent Note: 打字统计会话存储请求迁到 Go

Status: implemented

## Problem

打字统计的 `session_store` 请求仍由 Rust 处理，Go 目录模式已经具备本地状态读取、上传准备和账号 HTTP 客户端。两种模式的入口行为分叉，宿主注入存储无法复用 Go 的请求校验和上传错误映射。

## Decision

`typing_upload_status`、`typing_upload_set` 和 `typing_upload` 在 `session_store` 模式由 Go 处理。Rust 只桥接 `account_access_token`，Go 负责本地上传状态、统计请求准备、账号令牌 HTTP 上传和结果映射。目录模式保持现有入口。

## Alternatives considered

继续把会话存储请求交给 Rust 会保留重复的网络 owner 和请求边界。让 Go 先构造文件会话再复用目录模式会绕过宿主存储，无法读取注入会话的令牌，因此采用令牌桥接。

## Consequences

移动宿主的打字统计设置和上传请求共用 Go 的账号客户端与校验。会话存储仍由 Rust 提供账号访问令牌，统计状态文件仍由宿主提供的统计目录保存。

## Verification

新增测试确认 `session_store` 的状态查询由 Go 返回本地状态并且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
