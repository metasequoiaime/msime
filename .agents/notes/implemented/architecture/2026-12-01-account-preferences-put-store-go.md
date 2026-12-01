# Agent Note: 账号偏好写入会话存储请求迁到 Go

Status: implemented

## Problem

账号 `preferences_put` 的 `session_store` 请求仍由 Rust 处理，目录模式已由 Go 负责偏好校验、账号请求和用户归属检查。

## Decision

`session_store` 的偏好写入由 Go 解析并校验文档，通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，再调用账号客户端。请求中的 `user_id` 与注入会话令牌身份不一致时返回取消错误。

## Alternatives considered

继续由 Rust 写入会保留重复网络 owner。把偏好本地应用和宿主目录写入一起迁移会扩大边界，因此本切片只迁移远端写入。

## Consequences

移动宿主的偏好写入与目录模式共享 Go 的会话生命周期、版本校验、用户归属检查和冲突错误映射，本地设置应用保持既有路径。

## Verification

新增合成 HTTPS 测试确认 `session_store` 偏好写入由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
