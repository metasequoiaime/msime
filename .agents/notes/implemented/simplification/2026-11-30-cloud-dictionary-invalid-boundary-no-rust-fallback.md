# Agent Note: 云词库超限请求不再回退 Rust

Status: implemented

## Problem

Go 已负责 `cloud_dictionary` 的请求解析、路径校验、快照操作和普通账号动作，但超过 Go 请求上限的输入仍会回退 Rust。无效的大请求因此绕过 Go 的统一错误码边界。

## Decision

超出 `cloudDictionaryGoRequestLimit` 或为空的请求直接返回 `invalid_cloud_dictionary`。保留 `session_store`、尚未迁移的快照操作和其他明确需要 Rust 的旧能力回退。

## Alternatives considered

- **把超限请求继续交给 Rust**：可以兼容旧实现的更大输入，但 Go 路由已经定义 4 MiB 上限，继续回退会让同一入口按宿主不同产生不同边界，因此不采用。
- **同时删除所有云词库 Rust fallback**：快照和注入会话仍有 Rust 依赖，超出本次边界收口范围，因此不采用。

## Consequences

过大或空的云词库请求不会再进入 Rust。合法普通动作、Go 快照动作以及保留的旧 Rust 能力不变。
