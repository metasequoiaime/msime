# Agent Note: 账号偏好读取会话存储请求迁到 Go

Status: implemented

## Problem

账号 `preferences_schema` 和 `preferences_load` 的 `session_store` 请求仍由 Rust 处理，目录模式已经通过 Go 账号客户端读取偏好数据。

## Decision

两个读取请求由 Go 校验，通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话并调用账号客户端。页面 schema 继续使用现有页面映射，偏好值继续返回共享结构。

## Alternatives considered

继续由 Rust 处理会保留重复的网络 owner。把读取和本地偏好应用一起迁移会扩大边界，因此本切片只处理远端读取。

## Consequences

移动宿主的偏好 schema 和偏好值读取与目录模式共享 Go 的会话生命周期、响应校验和错误映射，本地设置应用保持现有路径。

## Verification

新增合成 HTTPS 测试确认两个 `session_store` 读取请求由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
