# Agent Note: 账号反馈会话存储请求迁到 Go

Status: implemented

## Problem

账号 `feedback` 的 `session_store` 请求仍由 Rust 处理，Go 已有反馈内容校验、附件构造和账号 multipart 请求能力。

## Decision

`session_store` 的反馈请求由 Go 完成输入校验、附件构造和账号提交，Rust 只桥接 `account_access_token`。目录模式继续支持匿名会话选择和原有路径。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。把目录模式的匿名反馈会话选择逻辑强行复制到注入存储会混淆宿主身份语义，因此使用注入令牌直接提交。

## Consequences

移动宿主的反馈提交与目录模式共享 Go 的字段清洗、截图校验、multipart 编码和错误映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 反馈由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
