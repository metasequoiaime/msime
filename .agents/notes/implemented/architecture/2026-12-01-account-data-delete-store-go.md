# Agent Note: 账号数据删除会话存储请求迁到 Go

Status: implemented

## Problem

账号 `data_delete` 的 `session_store` 请求仍由 Rust 处理。远端账号数据删除可以直接通过 Go 客户端完成，但语音数据还依赖宿主匿名会话清理。

## Decision

不包含 `voice` 的 `session_store` 数据删除由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，再校验并调用账号客户端。包含 `voice` 的请求继续由 Rust 处理，以保留匿名语音样本清理事务。

## Alternatives considered

把包含语音的删除一起迁移会绕过宿主匿名会话存储。继续把所有数据删除交给 Rust 会保留可独立迁移的远端操作，因此只迁移不含语音的请求。

## Consequences

移动宿主可直接使用 Go 的会话生命周期删除偏好、词库、常用语和剪贴板数据，语音删除保持现有清理语义。

## Verification

新增合成 HTTPS 测试确认不含语音的 `session_store` 删除由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
