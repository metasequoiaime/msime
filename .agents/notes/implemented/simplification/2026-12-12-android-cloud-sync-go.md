# Agent Note: Android 云同步移除 JNI Rust 回退

Status: implemented

## Problem

Android 无会话同步信号和带会话同步任务都已经有 Go Core 的 `cloud_sync` 路由，但 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的两类云同步调用只接受 Go Core 的完整信封。同步信号失败返回既有 `null`，带会话任务失败抛出 `cloud_sync_unavailable`。无上下文兼容路径保持不变。

设备迁移辅助随后已改为带 `Context` 的 Go Core 路径，见[Android 云同步迁移辅助移除无上下文 JNI 入口](2026-12-12-android-cloud-sync-no-jni-entry.md)。

## Alternatives considered

保留回退会让同步状态文件和账号会话在两个 owner 之间切换，可能重复提交或丢失进度。把同步状态机迁到 Java 超出本片，因此只收口路由边界。

## Consequences

Android 云同步真实业务统一由 Go Core 处理，Core 失联时沿用各调用方现有失败契约，不会静默切回 Rust。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
