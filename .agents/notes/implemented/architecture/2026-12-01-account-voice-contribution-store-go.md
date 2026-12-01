# Agent Note: 语音贡献会话存储请求迁到 Go

Status: implemented

## Problem

账号 `voice_contribution` 的 `session_store` 请求仍由 Rust 处理，Go 已有音频 WAV 校验、multipart 构造和账号上传接口。

## Decision

`session_store` 的语音贡献由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，完成输入和音频校验、multipart 上传和回执校验。目录模式继续使用匿名会话选择。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。复用目录模式的匿名文件会话会绕过宿主注入存储，因此复用已有的 Go 宿主存储适配器。

## Consequences

移动宿主的语音贡献与目录模式共享 Go 的会话生命周期、音频格式校验、请求构造和错误映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 语音贡献由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
