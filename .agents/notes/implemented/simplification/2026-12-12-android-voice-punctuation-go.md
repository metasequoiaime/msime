# Agent Note: Android 语音标点移除 JNI Rust 回退

Status: implemented

## Problem

Android 带 `Context` 的语音标点处理已经有 Go Core 的 `voice_punctuation` 路由，但 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的标点处理只接受 Go Core 的完整信封。Core 不可用、协议无效或处理失败时返回原文，保持已有的失败保护行为。无 `Context` 的兼容入口继续使用 JNI 入口。

## Alternatives considered

保留回退会让同一识别结果由两套规则处理。把标点规则复制到 Java 会重新产生业务 owner，因此不采用。

## Consequences

Android 真实语音结果的标点规则统一由 Go Core 决定，Core 暂时不可用时不会改写或丢弃原文。

后续兼容入口收窄见[Android 语音标点兼容入口收窄](2026-12-12-android-voice-punctuation-compat-go.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
