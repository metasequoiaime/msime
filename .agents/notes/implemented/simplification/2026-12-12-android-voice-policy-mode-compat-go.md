# Agent Note: Android 语音策略模式兼容入口收窄

Status: implemented

## Problem

Android 语音页面的网络分类、旧版鉴权、状态文案和本地模型状态都已经由带 `Context` 的 Go Core 路径提供，但 `VoiceProviderPolicy` 仍保留四个无上下文 JNI 兼容方法。它们只有设备回归调用方，设置页面没有使用，继续让状态和策略存在另一条 Rust owner。

## Decision

移除 `network(String)`、`legacyAuth(String)`、`localStatus(boolean, boolean)`、`status(String, String)` 和 `status(String, String, boolean)`。设备回归改为调用带 `Context` 的 Go Core 方法，验证仍使用合成服务状态和本地模型状态。严格 JSON 解析器和底层 JNI 导出本片不删除，底层合同留给独立收编切片。

## Alternatives considered

保留无上下文入口可以让设备回归少改几处，但会让测试继续绕过 Go Core，并把没有产品调用方的 JNI Rust 路径当成可用兼容面。一次性删除 `NativeClient` 中的原生导出会同时影响仍在验证的其他语音运行时边界，超出本片范围。

## Consequences

Android 语音设置的策略、鉴权和状态查询只剩 Go Core 的带 `Context` 路径，旧设备回归不再调用无上下文入口。底层 JNI 方法仍保留，后续收编需要同步 `NativeClient`、`client_jni.cpp`、验证脚本和导出清单。

## Verification

通过 `pnpm run verify-notes`、`git diff --check`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。Android 全量编译和设备验收仍受主线已有 Java 编译错误与本机未配置 `ANDROID_SDK_ROOT` 阻断。
