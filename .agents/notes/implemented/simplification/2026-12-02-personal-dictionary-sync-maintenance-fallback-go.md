# Agent Note: 个人词库同步维护租约缺失时不回退 Rust

Status: implemented

## Problem

`personal_dictionary_sync` 已经在 Go 中拥有个人词库 Engine 和队列状态编排，但当 Engine 已注入、维护租约适配器缺失时仍把带待处理请求的整次同步交给 Rust。这样会掩盖 Go 宿主接线错误，并让同一份队列在相同的 Engine 条件下切换实现。

## Decision

Engine 已注入且队列需要写入时，如果维护租约适配器缺失，Go 直接返回 `dictionary access unavailable`，不调用 Rust。没有 Engine 的请求仍保留原 Rust 路径，移动和旧宿主行为不因本片改变。

## Alternatives considered

- **继续回退 Rust**。可以兼容旧 settings-host，但会隐藏 Go 维护租约没有接线的问题，并保留两份队列写入实现，因此没有采用。
- **在 Go 中绕过维护租约直接写 Engine**。会破坏输入会话与词库维护的互斥契约，因此没有采用。

## Consequences

桌面 Go Engine 接线缺失会明确暴露为维护不可用，待处理队列不会被另一份 Rust 实现接管。没有 Go Engine 的平台仍保留 Rust owner。回归测试确认待处理队列保持不变且 Rust 未被调用。

相关边界见[个人词库同步 Go 边界](../architecture/2026-11-21-personal-dictionary-sync-go-boundary.md)和[个人词库 Engine 回退移除](../architecture/2026-11-21-personal-dictionary-engine-fallback-removal.md)。
