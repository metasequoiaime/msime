# Agent Note: Android 语音标点移除无上下文内部分支

Status: implemented

## Problem

语音标点的无上下文公开入口已经在前一刀移除，但 `VoicePunctuation.apply(Context, ...)` 内仍保留 `context == null` 时调用 `NativeClient.voicePunctuation` 的分支。当前三个生产调用方都传入真实 `Context`，该分支没有合法调用者，却继续保留第二个业务 owner。

前一刀的兼容入口收窄记录见[Android 语音标点兼容入口收窄](2026-12-12-android-voice-punctuation-compat-go.md)。

## Decision

`VoicePunctuation.apply` 直接调用带 `Context` 的 `voice_punctuation` Go Core 路径，移除 `context == null` 的 JNI 分支。Core 返回无效信封或调用失败时仍返回原文，保持现有容错行为。

## Alternatives considered

保留空上下文分支可以为未来未传入 `Context` 的调用留下回退，但当前签名和所有调用者都要求上下文，保留它会掩盖接线错误并继续扩大 JNI 业务边界，因此不采用。把标点规则复制到 Java 会产生第二份实现，因此不采用。

## Consequences

语音标点 Java 层不再调用 `NativeClient.voicePunctuation`，真实识别路径和失败语义保持不变。底层 JNI 导出仍留给独立的合同收编切片。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。Android 全量编译和设备模拟器验收仍受当前环境缺少 `ANDROID_SDK_ROOT` 限制，未据此宣称设备验证完成。
