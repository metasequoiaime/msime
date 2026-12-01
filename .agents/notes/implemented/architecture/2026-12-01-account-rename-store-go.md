# Agent Note: 账号昵称修改会话存储请求迁到 Go

Status: implemented

## Problem

账号 `rename` 的 `session_store` 请求仍由 Rust 处理，目录模式已经由 Go 完成昵称修改并重新读取个人资料。

## Decision

`session_store` 的昵称修改由 Go 校验动作，通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，再调用账号客户端修改并重新读取个人资料。个人资料页面映射保持现有实现。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。只发送修改而不读取更新后的资料会改变现有返回值，因此保留修改后的资料读取步骤。

## Consequences

移动宿主的昵称修改与目录模式共享 Go 的会话生命周期、请求响应校验和页面映射，不改变宿主存储事务。

## Verification

新增合成 HTTPS 测试确认 `session_store` 昵称修改由 Go 发出修改和资料读取请求，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
