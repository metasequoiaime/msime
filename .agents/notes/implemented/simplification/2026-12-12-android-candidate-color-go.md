# Agent Note: Android 候选选中文字颜色移除 JNI Rust 回退

Status: implemented

## Problem

Android 候选选中文字颜色补丁已经有 Go Core 的 `candidate_color_update` 路由，但带 `Context` 的入口在 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的补丁只接受 Go Core 的完整信封，失败时沿用 `candidate_color_update_failed`。无上下文兼容入口保持不变。

## Alternatives considered

保留回退会让主题和候选皮肤重置规则在两个实现之间分叉。把颜色补丁规则复制到 Java 会产生新的 owner，因此不采用。

## Consequences

Android 真实候选颜色更新统一由 Go Core 计算，Core 失败时不会写入另一份 Rust 结果。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
