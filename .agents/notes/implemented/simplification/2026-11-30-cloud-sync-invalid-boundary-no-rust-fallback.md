# Agent Note: 云同步无效请求不再回退 Rust

Status: implemented

## Problem

Go 已实现云同步本地状态、旧 iOS 导入、目录会话状态和词库重置，但空请求、超限请求、JSON 解码失败或缺少操作时仍会交给 Rust。未知操作和 Android 旧导入仍保留 Rust fallback。

## Decision

Go 直接返回 `cloud_sync_invalid`，覆盖空请求、超限请求、无法解析的请求和缺少操作。保留未知非空操作、Android 旧导入形状、注入会话以及运行编排这些仍由 Rust 负责的路径。

## Alternatives considered

- **所有未知或无效请求都继续交给 Rust**：会让 Go 已拥有的本地状态接口依赖 Rust 错误边界，因此不采用。
- **删除所有 cloud_sync Rust fallback**：运行编排和移动端旧导入仍未完全迁移，超出本次边界收口范围，因此不采用。

## Consequences

Go 云同步入口对空、超限和结构无效请求保持统一错误码，不再触发 Rust。合法 Go 状态操作和仍未迁移的 Rust 操作保持原行为。
