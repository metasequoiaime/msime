# Agent Note: 账号诊断管理会话存储请求迁到 Go

Status: implemented

## Problem

账号 `diagnostics_state`、`diagnostics_regenerate_token` 和 `diagnostics_delete` 的 `session_store` 请求仍由 Rust 处理，Go 已有对应账号接口和响应校验。

## Decision

三个诊断管理请求由 Go 校验用户归属并调用账号客户端，Rust 只桥接 `account_access_token`。用户标识不一致时返回取消错误，避免跨账号操作。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。忽略请求中的 `user_id` 会移除现有的账号归属保护，因此保留显式比对。

## Consequences

移动宿主的诊断状态、令牌重置和删除与目录模式共享 Go 的请求和错误映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 诊断状态由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
