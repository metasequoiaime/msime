# Agent Note: Android AI 与语音服务商目录路由到 Go

Status: implemented

## Problem

`ai_provider_catalog` 和 `voice_provider_catalog` 的 Go handler 只读取编译进来的服务商目录，不访问网络、凭据或设备，但 Android 仍由 Rust dispatcher 处理。

## Decision

路由表把静态目录方法的 Go 范围扩展到 Android，并把 `voice_provider_catalog` 扩展到 iOS。现有 `core/providers/ai` 和 `core/providers/voice` 目录继续作为唯一数据来源。HarmonyOS 继续使用 Rust，因为它没有对应的 `msime_client_voice_provider_catalog` NAPI 桥接入口，并保留逐方法回退。

## Alternatives considered

继续让 Android 走 Rust 会保留同一静态目录的双实现入口。为 Android 复制目录数据会让服务商表发生漂移，因此没有采用。

## Consequences

Android core 直接返回 Go 生成的 AI 和语音服务商目录，调用过程不产生网络或本地状态副作用。真机验证只使用合成请求和 Rust fallback fixture。

验证覆盖 Go race、Android 目标 vet、Android arm64 交叉编译、路由生成、iOS 定向路由测试、`git diff --check`、笔记校验和 Pixel 3 XL 真机（serial `8AFY0K0SC`，API 31）的目录响应与逐方法 Rust 回退测试。
