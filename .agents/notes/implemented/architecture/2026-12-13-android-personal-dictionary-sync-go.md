# Agent Note: Android 个人词库同步改走 Go Core

Status: implemented

## Problem

Android 的输入法启动同步已经通过 `CoreClientCalls.personalDictionarySync` 连接 Go Core，但 `personal_dictionary_sync` 路由仍把 Android 解析为 Rust。Android 的 Go Core 已注入 `PersonalDictionaryEngine` 和维护租约，路由边界因此落后于实际宿主能力。

## Decision

Android 的 `personal_dictionary_sync` 默认由 Go Core 处理。Go 使用 Android 进程唯一的 Engine 和维护租约刷新 `PersonalDictionaryStore`，处理空队列刷新以及带待应用请求的批次同步。Java 继续负责启动时机、空闲重试和提示，`MSIME_CORE_ROUTE=personal_dictionary_sync=rust` 保留为逐方法回退。移动个人词库请求后来由[Android 个人词库请求改走 Go Core](../architecture/2026-12-13-android-personal-dictionary-request-go-route.md)单独切换，本片只记录同步入口。

这项决定收窄并取代[个人词库同步 Go 边界](2026-11-21-personal-dictionary-sync-go-boundary.md)中“Android 专用调用继续由 Rust 负责”的事实。原决定建立时 Android Go Core 尚未注入 Engine 与维护租约，当前宿主接线已经补齐，因此不再保留该平台差异。

## Alternatives considered

- **继续让 Android 走 Rust。** 这能保留原有设备路径，但会让同一个 `CoreClientCalls` 入口在不同平台使用不同业务 owner，也浪费 Android Go Core 已经提供的 Engine 接线，因此不采用。
- **先迁移 `personal_dictionary_request` 再迁移同步。** 个人词库请求还承载移动队列和完整 ABI 边界，本片只需要同步的现有 Go Engine 能力，合并两个入口会扩大维护锁和请求契约范围，因此保留为后续独立切片。

## Consequences

Android 输入法启动同步与桌面、iOS 共用 Go 路由，Core 失败时由既有异常处理继续启动并等待下次空闲重试。同步的 Engine 文件格式、维护租约和队列状态没有复制到 Java。Android 仍保留 Rust 的个人词库请求入口和显式路由回退。

## Verification

通过 Go `core/svc`、`core/router` 和 `apps/settings-nsgo/internal/rust` 单测、vet、无 SQLite 合同检查、笔记校验和 Android 构建标签路由编译测试。Android 全量编译和模拟器验收受本机未配置 `ANDROID_SDK_ROOT` 限制，未据此宣称设备验证完成。
