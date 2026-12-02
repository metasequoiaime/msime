# Agent Note: 账号访问令牌的宿主存储路径迁到 Go

Status: implemented

## Problem

`account_access_token` 的目录模式已经由 Go 创建账号会话并选择登录账号或匿名账号，但移动宿主传入 `session_store` 时仍拒绝请求。Rust 因此继续拥有这条入口的宿主存储分支，和其它已经迁到 Go 的账号操作形成重复边界。

## Decision

`account_access_token` 接受 `directory` 和 `session_store` 二选一。`session_store` 路径复用 Go 的 `newSessionStoreBackend`、`HostSessionStorage` 和 `SharedAccessTokenIn`，登录会话优先，没有登录会话时使用匿名会话。目录路径的校验、文件布局、网络前置条件和 `rejected_token` 行为保持原有实现。

宿主存储的读写、锁和布局信息仍经 `session_store` Rust 原语提供。Go 只拥有访问令牌选择和账号客户端请求，测试确认成功路径不调用 `account_access_token` Rust 回退。

## Alternatives considered

继续把移动请求交给 Rust 可以避免新增 Go 分支，但会保留两个访问令牌实现，并使移动端不能复用 Go 账号客户端的错误映射和令牌选择逻辑，因此不采用。

## Consequences

移动宿主的账号访问令牌入口与目录模式共用 Go 实现，后续账号客户端行为只需维护一份。宿主存储适配器本身仍是 Rust 原语，完整迁移它需要另一个跨 ABI 的切片。
