# Agent Note: Android 云剪贴板操作移除 JNI Rust 回退

Status: implemented

## Problem

Android 云剪贴板中继的普通操作和端到端 HTTP 交换已经有 Go Core 路由，但带 `Context` 的真实调用在 Core 无效或失败时仍回退 JNI Rust。

## Decision

带 `Context` 的 `relay_cloud_clipboard` 和 `relay_cloud_clipboard_exchange` 只接受 Go Core 的完整信封。Core 不可用时返回现有的云剪贴板错误，不再切换到 JNI Rust。无上下文兼容入口保持不变。

## Alternatives considered

保留回退会让同一个已打开的中继在 Core 失联时切换实现，破坏请求状态和凭据 owner。把操作状态机迁入 Java 超出本片，因此只收口调用边界。

## Consequences

Android 云剪贴板真实操作统一由 Go Core 处理，Core 失败时显式失败，不会静默改变后端。

无上下文中继打开和选路入口随后已移除，见[Android 云剪贴板中继移除无上下文 JNI 入口](2026-12-12-android-cloud-relay-no-jni-entry.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
