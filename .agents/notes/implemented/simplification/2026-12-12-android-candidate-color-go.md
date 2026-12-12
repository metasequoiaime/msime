# Agent Note: Android 候选选中文字颜色移除 JNI Rust 回退

Status: implemented

## Problem

Android 候选选中文字颜色补丁已经有 Go Core 的 `candidate_color_update` 路由，但带 `Context` 的入口在 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

补丁只接受带 `Context` 的 Go Core 完整信封，失败时沿用 `candidate_color_update_failed`。仓库内唯一调用方已经提供 `Context`，无上下文兼容入口随后删除。

## Alternatives considered

保留无上下文入口会让主题和候选皮肤重置规则继续暴露第二个业务 owner。把颜色补丁规则复制到 Java 会产生新的 owner，因此不采用。

## Consequences

Android 候选颜色更新统一由带 `Context` 的 Go Core 计算，Core 失败时不会写入另一份 Rust 结果。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
