# Agent Note: 语音贡献会话存储请求迁到 Go

Status: implemented

## Problem

账号 `voice_contribution` 的 `session_store` 请求仍由 Rust 处理，Go 已有音频 WAV 校验、multipart 构造和账号上传接口。

## Decision

`session_store` 的语音贡献由 Go 完成输入和音频校验、multipart 上传和回执校验，Rust 只桥接 `account_access_token`。目录模式继续使用匿名会话选择。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。复用目录模式的匿名文件会话会绕过宿主注入存储，因此使用令牌桥接。

## Consequences

移动宿主的语音贡献与目录模式共享 Go 的音频格式校验、请求构造和错误映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 语音贡献由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
