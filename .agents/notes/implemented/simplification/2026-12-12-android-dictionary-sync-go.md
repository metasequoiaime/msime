# Agent Note: Android 字典同步移除 JNI Rust 回退

Status: implemented

## Problem

Android WebDAV 字典同步带 `Context` 的调用已经路由到 Go Core 的 `dictionary_sync`，但 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的同步请求只接受 Go Core 的完整信封，Core 不可用时按 `invalid_response` 失败。无上下文兼容入口继续使用旧 JNI 路径。

## Alternatives considered

保留回退会让同步状态机在 Core 失联时切换到另一套实现，可能造成状态和租约不一致。把同步状态机重新复制到 Java 会扩大迁移范围，因此不采用。

## Consequences

Android 真实字典同步只有 Go Core 一个业务 owner，Core 失败时明确失败并沿用现有错误处理。

无上下文兼容入口随后已移除，见[Android 字典同步移除无上下文 JNI 入口](2026-12-12-android-dictionary-sync-no-jni-entry.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
