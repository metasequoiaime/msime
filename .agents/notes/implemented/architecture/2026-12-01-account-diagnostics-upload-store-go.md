# Agent Note: 账号诊断上传会话存储请求迁到 Go

Status: implemented

## Problem

账号 `diagnostics_upload` 的 `session_store` 请求仍由 Rust 处理，Go 已有本地诊断包构造、脱敏和账号上传接口。

## Decision

`session_store` 的诊断上传由 Go 完成诊断包构造、令牌提交和回执映射，Rust 只桥接 `account_access_token`。目录模式继续使用原有共享账号或匿名会话选择。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。把宿主匿名会话选择复制到 Go 会改变会话语义，因此注入存储使用令牌桥接。

## Consequences

移动宿主的诊断上传与目录模式共享 Go 的本地文件校验、脱敏、请求限制和错误映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 诊断上传由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
