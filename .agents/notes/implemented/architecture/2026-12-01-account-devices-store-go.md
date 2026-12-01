# Agent Note: 账号设备列表会话存储请求迁到 Go

Status: implemented

## Problem

账号 `sessions_list` 的 `session_store` 请求仍由 Rust 处理，目录模式已通过 Go 账号客户端读取设备列表。

## Decision

`session_store` 的 `sessions_list` 由 Go 校验，通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话并调用账号客户端。`session_revoke` 继续保留原路径，因为撤销当前设备可能需要本地登录态退出事务。

## Alternatives considered

把撤销当前设备和设备列表一起迁移会引入会话退出与本地存储更新边界，因此本切片只迁移无状态的设备列表读取。

## Consequences

移动宿主的设备列表与目录模式共用 Go 的会话生命周期、响应校验和错误映射，设备撤销行为保持原有实现。

## Verification

新增合成 HTTPS 测试确认 `session_store` 设备列表由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
