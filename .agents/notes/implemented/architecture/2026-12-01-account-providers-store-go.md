# Agent Note: 账号提供商会话存储请求迁到 Go

Status: implemented

## Problem

账号 `providers` 的 `session_store` 请求仍由 Rust 处理，目录模式已经由 Go 账号客户端读取提供商配置。

## Decision

`session_store` 的提供商读取由 Go 直接调用公开提供商接口，Rust 不再接收该业务请求。该接口不需要会话令牌，仍通过注入网络客户端访问。

## Alternatives considered

继续由 Rust 处理会保留重复的网络 owner。把它和需要登录令牌的账号偏好或个人资料一起迁移会扩大切片边界，因此单独迁移无状态读取。

## Consequences

移动宿主的提供商列表与目录模式共享 Go 的响应校验和页面映射。

## Verification

新增合成 HTTPS 测试确认 `session_store` 提供商请求由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
