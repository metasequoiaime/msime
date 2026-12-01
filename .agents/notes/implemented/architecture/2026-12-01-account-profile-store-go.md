# Agent Note: 账号个人资料会话存储请求迁到 Go

Status: implemented

## Problem

账号 `profile` 的 `session_store` 请求仍由 Rust 处理，目录模式已经通过 Go 账号客户端读取个人资料。

## Decision

`session_store` 的个人资料读取由 Go 通过注入会话令牌调用账号客户端，使用现有个人资料校验和页面映射。Rust 只桥接 `account_access_token`。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。把个人资料缓存回写到宿主会话存储会扩大本切片的写入边界，因此只迁移请求和返回映射。

## Consequences

移动宿主可共享 Go 的个人资料响应校验和页面结构，账号会话存储仍由 Rust 负责令牌生命周期。

## Verification

新增合成 HTTPS 测试确认 `session_store` 个人资料读取由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
