# Agent Note: 常用语会话存储请求迁到 Go

Status: implemented

## Problem

账号 `phrases_load` 和 `phrases_save` 的 `session_store` 请求仍由 Rust 处理，目录模式已经使用 Go 账号客户端。

## Decision

两个 `session_store` 请求由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，复用常用语校验和账号 HTTP 客户端。目录模式保持原有入口。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。通过文件会话复用目录模式会绕过宿主注入的会话存储，因此复用已有的 Go 宿主存储适配器。

## Consequences

移动宿主的常用语读取和保存与目录模式共享 Go 的会话生命周期、校验、请求和错误映射。

## Verification

新增合成 HTTPS 测试确认 `phrases_load` 的 `session_store` 请求由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
