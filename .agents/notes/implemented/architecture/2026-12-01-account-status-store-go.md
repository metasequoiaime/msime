# Agent Note: 账号状态会话存储请求迁到 Go

Status: implemented

## Problem

账号 `status` 的 `session_store` 请求仍由 Rust 处理，目录模式已经通过 Go 账号客户端读取当前用户状态。

## Decision

`session_store` 的状态读取由 Go 调用账号资料接口并复用现有状态页面映射。Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，匿名会话继续返回空用户。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。通过文件会话构造状态会绕过宿主注入存储，继续使用 Rust 的令牌桥接又会保留重复的账号会话 owner，因此复用已有的 Go 宿主存储适配器。

## Consequences

移动宿主的账号状态与目录模式共享 Go 的资料校验和状态页面结构。

## Verification

新增合成 HTTPS 测试确认实名和匿名 `session_store` 状态读取由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
