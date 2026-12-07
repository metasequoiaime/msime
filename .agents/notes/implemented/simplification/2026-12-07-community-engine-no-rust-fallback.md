# Agent Note: 社区完整请求移除 Rust 回退

Status: implemented

## Problem

社区 Go 路由已经通过 `CommunityEngine` 接口承载移动宿主和桌面 Engine 的完整请求，但缺少适配器时仍把会话存储下的未知社区动作转给 Rust。该路径让 Go 路由在缺少迁移 owner 时继续依赖旧 Rust handler。

## Decision

`communityRustBoundary` 在 `CommunityEngine` 未注入时直接返回 `engine_unavailable`。注入适配器时仍调用同一窄接口并保留其响应和错误映射。请求形状校验、已知社区操作和脚本、皮肤的独立能力检查保持不变。

## Alternatives considered

继续调用 `Deps.Rust` 可以兼容旧宿主，但会保留社区完整请求的 Rust owner，与 Go 路由已声明的迁移边界冲突，因此不采用。把所有社区操作都改写成 Go 会复制移动宿主的原生 ABI，超出本切片范围，因此不采用。

## Consequences

没有 `CommunityEngine` 的进程会明确报告 `engine_unavailable`，不会暗中回退到 Rust。提供适配器的生产路径行为不变，测试覆盖适配器调用和缺失适配器时禁止 Rust 调用。
