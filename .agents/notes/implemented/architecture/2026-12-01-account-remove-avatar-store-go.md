# Agent Note: 删除头像会话存储请求迁到 Go

Status: implemented

## Problem

账号 `remove_avatar` 的 `session_store` 请求仍由 Rust 处理，目录模式已经由 Go 完成远端删除并读取更新后的个人资料。

## Decision

`session_store` 的头像删除由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，调用账号客户端删除头像，再读取个人资料并复用页面映射。头像上传和本地文件处理保持独立。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。只发送删除而不读取更新后的资料会改变现有返回值，因此保留资料读取步骤。

## Consequences

移动宿主的头像删除与目录模式共享 Go 的会话生命周期、远端请求和返回映射，不改变宿主会话存储语义。

## Verification

新增合成 HTTPS 测试确认 `session_store` 删除头像由 Go 发出删除和资料读取请求，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
