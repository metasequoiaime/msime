# Agent Note: Android 云剪贴板中继移除 JNI Rust 回退

Status: implemented

## Problem

Android 云剪贴板中继的选路查询和 WebDAV 测试已经有 Go Core 路由，但带 `Context` 的入口在 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的 `cloud_clipboard_source` 和 `cloud_clipboard_webdav_probe` 只接受 Go Core 的完整信封。Core 不可用时返回 `invalid_response`，无上下文兼容入口保持不变。

## Alternatives considered

保留回退会让中继配置在 Core 失联时切换到另一套文件和网络状态机，可能把内容发往错误的后端。把云剪贴板状态机再复制到 Java 会扩大迁移范围，因此不采用。

## Consequences

Android 带上下文的云剪贴板选路和 WebDAV 测试统一由 Go Core 决定，失败时沿用现有错误处理，不会静默切回 Rust。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
