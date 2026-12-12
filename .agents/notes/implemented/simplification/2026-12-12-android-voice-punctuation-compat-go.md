# Agent Note: Android 语音标点兼容入口收窄

Status: implemented

## Problem

Android 语音识别的真实调用方都已传入 `Context`，由 `voice_punctuation` Go Core 路径处理最终文本，但 `VoicePunctuation.apply(String, String)` 仍暴露无上下文 JNI 兼容入口。它只有纯 Java 冒烟调用方，没有产品调用方。

## Decision

移除无上下文 `apply`，保留带 `Context` 的 Go Core 路径。纯 Java 冒烟只验证模式归一化和标签，不再调用需要 JNI 的文本处理入口。Core 失败时带上下文路径继续返回原文，保持已有数据保护行为。

## Alternatives considered

保留无上下文入口可以让 JVM 冒烟继续验证失败回退，但会保留没有生产调用方的 JNI Rust owner。为 JVM 冒烟复制标点算法会形成第二份规则，因此不采用。

## Consequences

真实 Android 识别结果只能从带 `Context` 的 Go Core 路径获取标点处理，纯 Java 冒烟不再暗示 JNI 是设置业务入口。底层 JNI 导出和其他语音运行时边界仍保留，等待独立收编。

带 `Context` 的实现中残留的空上下文分支随后已移除，见[Android 语音标点移除无上下文内部分支](2026-12-12-android-voice-punctuation-null-path.md)。

## Verification

通过 `pnpm run verify-notes`、`git diff --check`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。Android 全量编译和设备验收仍受主线已有 Java 编译错误与本机未配置 `ANDROID_SDK_ROOT` 阻断。
