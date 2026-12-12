# Agent Note: 个人词库同步入口接入 Go 路由

Status: implemented

## Problem

桌面 `personal_dictionary_request` 已经由 Go 负责 Engine-owned 的列表、编辑和重置子集，但 `personal_dictionary_sync` 仍直接进入 Rust dispatcher。同步队列、批处理和维护锁因此没有统一的 Go 路由边界，后续 Engine 迁移需要同时改动两个入口。

## Decision

Go 在 macOS、Linux 和 Windows 默认接管 `personal_dictionary_sync`。入口保留 Rust 的 1 MiB 请求上限和 JSON 对象边界。没有待应用请求、没有 kind 或 query 筛选且已注入 `PersonalDictionaryEngine` 时，Go 读取并更新 `sync.json` 的缓存页，复用现有 Engine 列表接口；缺少 Engine、请求带待应用编辑或筛选条件时继续把原始请求交给 Rust fallback。没有 Rust fallback 时返回 `host_unavailable`。个人词库待应用队列、Engine 批处理、维护租约和 Android 专用调用继续由 Rust 负责。

## Alternatives considered

- **在本片中复制同步队列和 Engine 维护锁。** 这会把请求状态、批内回执、失败重试和 Engine 事务一起搬入 Go，超出已有 `PersonalDictionaryEngine` 的列表、编辑、重置接口，不能保证与 Rust 的批处理语义一致。
- **继续把同步入口固定在 Rust。** 这样桌面个人词库的两个入口仍有不同路由边界，后续迁移会再做一次请求校验，因此没有采用。

## Consequences

桌面个人词库同步现在经过 Go 路由，空闲刷新页可以不启动 Rust dispatcher，参数错误和缺少 fallback 的行为可在 Go 核心测试。Rust 仍是待应用队列和维护窗口的 owner，`MSIME_CORE_ROUTE=personal_dictionary_sync=rust` 可显式回退。后续若迁移完整同步业务，必须复用当前 Go 入口，并补入 Engine 批处理和维护租约能力后再删除 pending 请求的 fallback。Android 的这一前置条件已在[Android 个人词库同步改走 Go Core](2026-12-13-android-personal-dictionary-sync-go.md)中兑现，Android 路由现按该后续决定处理。

定向测试覆盖有效请求转发、空闲刷新页、请求上限和缺少 Rust fallback 的 envelope，路由生成表和桌面路由分类也同步更新。

完整待处理队列和维护租约边界后来由[个人词库同步批处理迁到 Go](2026-11-29-personal-dictionary-sync-go.md)扩展。本文保留最初把同步入口接入 Go 路由、但暂不复制队列的调查依据。
