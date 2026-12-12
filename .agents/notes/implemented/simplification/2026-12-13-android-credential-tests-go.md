# Agent Note: Android 凭据测试改走 Go Core

Status: implemented

## Problem

Android 语音和翻译设置页的“测试连接”仍由 `ServiceCredentialTest` 直接调用 `NativeClient.testVoiceCredential` 与 `NativeClient.testApiCredential`。Go Core 已有对应的网络探测、参数校验和服务策略，但这两条真实产品路径没有使用它们。

## Decision

`ServiceCredentialTest` 接收 `Context`，通过 `CoreClientCalls` 调用 `test_voice_credential` 与 `test_api_credential`。Android 路由默认由 Go Core 处理，Java 保持结果解析和失败提示。Go 返回业务失败 envelope 时不重复调用 JNI，`MSIME_CORE_ROUTE=<method>=rust` 仍可逐方法回退。`providers.test_api_credential` 和其他凭据入口不在本片范围。

## Alternatives considered

- **保留 NativeClient 直连。** 这样改动最小，但 Android 的网络策略和 Go Core 的服务实现无法成为真实产品路径的唯一 owner，因此不采用。
- **把凭据测试逻辑复制到 Java。** 这会重复服务目录、地址校验和响应策略，继续扩大 Java 与共享层的差异，因此不采用。

## Consequences

语音和翻译设置的测试请求统一经过 Go Core 的网络服务。Core 不可用时页面显示既有失败提示，旧 JNI 导出保留给显式回退和底层合同检查。Android 的业务失败语义和测试按钮生命周期不变。

## Verification

通过 Go `core/svc`、`core/router` 和 `apps/settings-nsgo/internal/rust` 单测、vet、无 SQLite 合同检查、笔记校验，以及 `GOOS=android GOARCH=arm64` 的 Android 构建标签路由测试编译。Android 全量编译和设备验收受本机未配置 `ANDROID_SDK_ROOT` 限制，未据此宣称已在设备验证。
