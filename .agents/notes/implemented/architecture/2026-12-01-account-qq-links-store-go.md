# Agent Note: QQ 绑定会话存储请求迁到 Go

Status: implemented

## Problem

账号 `qq_links`、`qq_link_redeem` 和 `qq_link_delete` 的 `session_store` 请求仍由 Rust 处理，目录模式已经由 Go 账号客户端完成这些请求。

## Decision

三个 QQ 绑定请求由 Go 完成动作校验、绑定码规范化、账号 HTTP 请求和响应校验，Rust 只桥接 `account_access_token`。目录模式保持原有入口。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。只迁移列表会让绑定和删除继续分叉，因此三个都属于同一无状态账号 API 切片。

## Consequences

移动宿主的 QQ 绑定列表、兑换和删除与目录模式共享 Go 客户端和错误映射，不改变本地会话文件语义。

## Verification

新增合成 HTTPS 测试确认三个 `session_store` QQ 请求由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
