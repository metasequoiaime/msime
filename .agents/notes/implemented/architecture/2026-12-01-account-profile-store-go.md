# Agent Note: 账号个人资料会话存储请求迁到 Go

Status: implemented

## Problem

账号 `profile` 的 `session_store` 请求仍由 Rust 处理，目录模式已经通过 Go 账号客户端读取个人资料。

## Decision

`session_store` 的个人资料读取由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，再调用账号客户端，使用现有个人资料校验和页面映射。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。把个人资料缓存回写到宿主会话存储会扩大本切片的写入边界，因此只迁移会话读取、请求和返回映射。

## Consequences

移动宿主可共享 Go 的个人资料响应校验、页面结构和账号会话生命周期，宿主安全存储仍由 `session_store` 原语提供。

## Verification

新增合成 HTTPS 测试确认 `session_store` 个人资料读取由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
