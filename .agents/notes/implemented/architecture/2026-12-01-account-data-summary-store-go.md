# Agent Note: 账号数据摘要会话存储请求迁到 Go

Status: implemented

## Problem

账号 `data_summary` 的 `session_store` 请求仍由 Rust 处理，目录模式已经由 Go 账号客户端读取远端数据摘要。

## Decision

`session_store` 的数据摘要读取由 Go 调用账号客户端并复用摘要校验。Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主登录会话，移动宿主没有目录模式的匿名语音会话，因此返回现有结果结构中的 `anonymous_voice: unknown`。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。把匿名语音本地存储和清理一起迁移会扩大边界，因此本切片只迁移登录账号的远端摘要；宿主会话则复用已有的 Go 存储适配器。

## Consequences

移动宿主的数据摘要读取与目录模式共享 Go 的远端校验和错误映射，匿名语音字段保持明确的未知状态。

## Verification

新增合成 HTTPS 测试确认 `session_store` 数据摘要由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。

宿主存储的匿名语音汇总已由 [宿主会话存储的数据摘要合并匿名语音迁到 Go](2026-12-02-account-data-summary-anonymous-voice-go.md) 补齐，原有的移动宿主边界仍然有效。
