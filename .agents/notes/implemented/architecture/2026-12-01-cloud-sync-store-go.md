# Agent Note: 云同步会话存储状态请求迁到 Go

Status: implemented

## Problem

云同步的 `session_store` 状态、开关和退出请求仍由 Rust 创建账号会话并处理。Go 已经拥有云同步状态文件和目录模式实现，移动宿主无法复用这套本地状态逻辑。

## Decision

`session_store` 模式的 `status`、`set_enabled` 和 `sign_out` 由 Go 处理。Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，将账号身份映射到云同步状态文件，并复用状态、开关和退出实现。同步运行和其他宿主专属动作继续保留 Rust。

## Alternatives considered

把所有云同步动作一起迁移会引入同步运行器、平台输入和快照队列，超出状态切片边界，因此保留运行路径。让 Go 构造文件会话会绕过宿主注入的会话存储，因此复用已有的 Go 宿主存储适配器。

## Consequences

移动宿主的云同步状态页、开关和退出操作共用 Go 的会话生命周期、状态文件校验和账号身份处理。同步运行仍使用既有 Rust 服务。

## Verification

新增测试确认 `session_store` 的三个状态操作由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `cloud_sync` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
