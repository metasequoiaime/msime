# Agent Note: Android 汉字读音查询改走 Go Core

Status: implemented

## Problem

Android 手写结果的汉字读音查询已经通过 `CoreClientCalls.dictionaryHansEntries` 连接 Go Core，Go Core 也已注入 Android 进程唯一的 `DictionaryHansEngine`。路由表仍把 Android 解析为 Rust，导致调用方虽然经过 Go Core socket，实际业务 owner 仍是旧 JNI 宿主。

## Decision

Android 的 `dictionary_hans_entries` 默认由 Go Core 处理。Go 只负责请求边界和结果封装，拼音查询继续调用注入的 Rust Engine。Core 连接、协议或业务失败由 Java 保持空字符串结果，`MSIME_CORE_ROUTE=dictionary_hans_entries=rust` 保留为逐方法回退。手写候选展示和异步代次校验不变。

这项决定收窄并取代[iOS 汉字词条预览入口迁到 Go](2026-12-03-ios-dictionary-hans-go-route.md)中“Android 保持 Rust 路由”的平台差异。此前 Android Engine 接线和 Java Core 调用已完成，当前只补齐路由范围。

## Alternatives considered

- **继续让 Android 走 Rust。** 这样无需改路由，但会让已接入 Go Core 的 Android 手写读音查询继续使用第二个业务 owner，因此不采用。
- **在 Go 中复制拼音查询。** 这会绕开 Engine 的词库和资源规范化，产生与其他平台不同的读音结果，因此不采用。

## Consequences

Android 手写读音查询与桌面、iOS 共用 Go 的请求和 Engine 适配边界。Core 不可用时沿用既有空结果，手写候选仍可正常展示。旧 JNI 导出保留给显式回退和底层合同检查，未在本片删除。

## Verification

通过 Go `core/svc`、`core/router` 和 `apps/settings-nsgo/internal/rust` 单测、vet、无 SQLite 合同检查、笔记校验，以及 `GOOS=android GOARCH=arm64` 的 Android 构建标签路由测试编译。Android 全量编译和设备验收受本机未配置 `ANDROID_SDK_ROOT` 限制，未据此宣称已在设备验证。
