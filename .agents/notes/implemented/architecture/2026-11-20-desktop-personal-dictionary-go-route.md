# Agent Note: 桌面个人词典窄路径接入 Go

Status: implemented

`list` 的筛选范围已由[个人词库筛选列表迁到 Go](2026-11-30-personal-dictionary-filtered-list-go.md)扩展，本文资源词典、队列、重置和移动端边界仍有效。

## Problem

桌面 `personal_dictionary_request` 仍整体交给 Rust。它同时承载移动端个人词典队列、资源词典浏览、导入报告、快照和学习习惯等语义，直接整体迁移会把维护锁、跨进程队列和偏好目录状态复制到 Go。桌面列表、编辑和重置只需要 Engine 已有的个人词典能力，可以先收窄边界。

## Decision

桌面 `darwin`、`linux`、`windows` 路由 `personal_dictionary_request` 到 Go。Go 仅在请求路径完整、未带移动队列状态、且操作为 `list`、`edit` 或 `reset` 时调用 `PersonalDictionaryEngine`。Engine 继续拥有词库文件、排序、租约和重置实现，Go 只转换 wire JSON 和错误码。

`list` 保留用户条目的 `source: "user"`、分页字段和 1 到 1000 的页大小限制。带种类筛选、查询、`user_only`、队列或资源词典语义的请求回退 Rust。带 `preferences_directory` 的重置请求也回退 Rust，以保留集合重排和学习快照清理语义。移动端没有 Go 路由。

## Alternatives considered

直接把整个 `personal_dictionary_request` 改成 Go 可以减少一次路由判断，但会复制 `PersonalDictionaryStore` 队列、集合重排、快照和学习习惯文件语义，且破坏 Engine 是词库唯一数据所有者的边界。继续全部使用 Rust 能保持现状，但无法推进桌面 Go 核心迁移，因此采用窄路径并保留回退。

## Consequences

桌面常用的个人词条列表、编辑和清除学习数据可以经 Go 核心到 Engine CAPI，移动端和复杂请求继续使用经过验证的 Rust 实现。Go 返回的列表包含来源字段，编辑和重置返回与桌面契约一致的成功字段。当前没有把资源词典浏览、导入、队列同步或跨沙箱重置迁移到 Go，这些能力需要单独设计和验证。

验证覆盖 `go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 与对应 `go vet`，并通过 `git diff --check`。本切片未进行真机 UI 验收，因为它只改变桌面设置服务路由，不改变移动宿主界面。

## iOS 宿主接线

iOS 将 `personal_dictionary_request` 接到 Go 路由。`cgoTransport` 仍注入完整 `PersonalDictionaryRequestEngine`，作为列表、编辑、重置、同步队列、快照和其他未迁移动作的原生回退。个人词库导入队列、队列编辑、文本导入、失败重试、失败清除、导出和更新状态等已经由 Go 持有的操作先在 Go 路由执行，不再经过 `msime_client_personal_dictionary_request`。Go 不重建 Engine 的词库文件、维护租约或移动端快照语义。`personal_dictionary_sync` 及其他平台保持原路由。

新增的 iOS 路由保留 `MSIME_CORE_ROUTE=personal_dictionary_request=rust` 回退。iOS 宿主链接测试因本机没有 `libmsime_host_api.a` 未运行，不能据此声称真机或模拟器验证完成。
