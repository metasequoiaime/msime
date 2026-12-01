# Agent Note: 账号头像上传会话存储请求迁到 Go

Status: implemented

## Problem

账号 `upload_avatar` 的 `session_store` 请求仍由 Rust 处理，Go 已有头像文件读取、图片格式校验、上传接口和个人资料读取能力。

## Decision

`session_store` 的头像上传由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，完成本地文件校验、账号上传和更新后资料读取。目录模式保持原有路径。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。只上传不读取更新后的资料会改变现有返回值，因此保留资料读取步骤。

## Consequences

移动宿主的头像上传与目录模式共享 Go 的会话生命周期、文件限制、图片格式校验、账号 HTTP 请求和页面映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 头像上传由 Go 发出上传和资料读取请求，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
