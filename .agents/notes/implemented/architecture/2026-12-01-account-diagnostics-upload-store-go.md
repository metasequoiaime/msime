# Agent Note: 账号诊断上传会话存储请求迁到 Go

Status: implemented

## Problem

账号 `diagnostics_upload` 的 `session_store` 请求仍由 Rust 处理，Go 已有本地诊断包构造、脱敏和账号上传接口。

## Decision

`session_store` 的诊断上传由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，完成诊断包构造、令牌提交和回执映射。目录模式继续使用原有共享账号或匿名会话选择。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。把宿主匿名会话选择复制到 Go 会改变会话语义，因此复用已有的 Go 宿主存储适配器。

## Consequences

移动宿主的诊断上传与目录模式共享 Go 的会话生命周期、本地文件校验、脱敏、请求限制和错误映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 诊断上传由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
