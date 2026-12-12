# Agent Note: Android 语音策略兼容入口收窄

Status: implemented

## Problem

Android 语音凭据和接口地址校验已经由带 `Context` 的 Go Core 路径提供，但 `VoiceProviderPolicy` 仍暴露没有产品调用方的无上下文 JNI 方法。设备回归和纯 Java 冒烟还直接调用这些旧入口，继续把 JNI Rust 当作设置策略的可用 owner。

## Decision

移除 `VoiceProviderPolicy.validCredential(String, String)` 和 `endpointProblem(String, String)`。设置页和设备回归统一调用带 `Context` 的 Go Core 方法。纯 Java 冒烟改为验证严格响应解析，接口规则和桥接行为由设备套件覆盖。`NativeClient` 中底层语音 JNI 方法本片不删除，留给独立的 JNI 合同收编切片处理。

## Alternatives considered

继续保留无上下文方法可以让旧冒烟直接复用 JNI，但会保留没有产品调用方的 Java 兼容面，并让测试继续绕过 Go Core。一次性删除底层 JNI 导出会同时改动录音和运行时仍共享的原生桥合同，超出本片的设置策略入口收窄范围。

## Consequences

Android 设置页的凭据和接口地址校验只有 Go Core 一个业务入口，Core 不可用时沿用既有拒绝保存和暂不可用提示。纯 Java 冒烟不再依赖 JNI 方法，设备冒烟仍验证真实 Go Core 请求、严格字段解析和运行时地址描述。底层 JNI 导出暂时保留，后续删除时需要同步 `NativeClient`、`client_jni.cpp`、验证脚本和导出清单。

剩余模式兼容入口随后收窄见[Android 语音策略模式兼容入口收窄](2026-12-12-android-voice-policy-mode-compat-go.md)。

## Verification

通过 `pnpm run verify-notes`、`git diff --check`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。Android 全量编译和设备验收仍受主线已有 Java 编译错误与本机未配置 `ANDROID_SDK_ROOT` 阻断。
