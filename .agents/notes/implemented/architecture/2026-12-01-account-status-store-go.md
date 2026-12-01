# Agent Note: 账号状态会话存储请求迁到 Go

Status: implemented

## Problem

账号 `status` 的 `session_store` 请求仍由 Rust 处理，目录模式已经通过 Go 账号客户端读取当前用户状态。

## Decision

`session_store` 的状态读取由 Go 调用账号资料接口并复用现有状态页面映射，Rust 只桥接 `account_access_token`。未登录的注入会话仍由账号令牌错误映射处理。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。通过文件会话构造状态会绕过宿主注入存储，因此采用令牌桥接。

## Consequences

移动宿主的账号状态与目录模式共享 Go 的资料校验和状态页面结构。

## Verification

新增合成 HTTPS 测试确认 `session_store` 状态读取由 Go 处理且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
