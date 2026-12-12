# Agent Note: Android 个人词库请求改走 Go Core

Status: implemented

## Problem

Android 的个人词库队列、词库更新和五笔查码已经通过 `CoreClientCalls.personalDictionaryRequest` 连接 Go Core，但路由表仍把 `personal_dictionary_request` 解析为 Rust。Go 侧已有移动列表、队列编辑、导入、更新状态和 `wubi_codes` 处理，真实请求因此没有使用这些实现。

## Decision

Android 的 `personal_dictionary_request` 默认由 Go Core 处理，并通过 `MobilePersonalDictionary` 标记保留移动端 `reset` 的固定不可用错误。Go 继续复用 `PersonalDictionaryStore` 的共享队列状态，Java 继续负责请求组装、结果解析和页面提示。`MSIME_CORE_ROUTE=personal_dictionary_request=rust` 保留为逐方法回退。需要 Rust 完整个人词库 ABI 的未迁移动作继续由 Go 返回既有边界错误，不在本片复制到 Java。

## Alternatives considered

- **只切换路由而不标记移动端。** 这样移动 `reset` 会误走 Engine 直接重置学习数据，突破现有移动端边界，因此不采用。
- **继续让 Android 走 Rust。** 这样已迁移的移动队列和查码业务仍有两个 owner，连接失败时也无法保持 Go 的队列错误语义，因此不采用。

## Consequences

Android 个人词库请求、同步和汉字读音查询共享 Go Core 的路由边界，移动端 reset 仍明确返回不可用。旧 JNI 入口保留给显式回退和底层合同检查，Java 业务不再在 Core 业务失败时重试旧入口。

## Verification

通过 Go `core/svc`、`core/router` 和 `apps/settings-nsgo/internal/rust` 单测、vet、无 SQLite 合同检查、笔记校验，以及 `GOOS=android GOARCH=arm64` 的 Android 构建标签路由测试编译。Android 全量编译和设备验收受本机未配置 `ANDROID_SDK_ROOT` 限制，未据此宣称已在设备验证。
