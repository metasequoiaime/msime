# Agent Note: Android 公告移除 JNI Rust 回退

Status: implemented

## Problem

Android 公告读取和关闭已经有 Go Core 的 `notices`、`notice_dismiss` 路由，但页面仍在 Core 失败或返回非信封时调用 JNI Rust。

## Decision

公告读取与关闭只接受 Go Core 的完整信封。Core 不可用时读取返回空列表，关闭返回失败，沿用现有页面容错。该类没有无上下文兼容入口。

## Alternatives considered

保留回退会让公告状态在两个存储 owner 之间切换。把公告缓存和渲染逻辑迁入 Go 不属于这条调用边界切片，因此不扩大范围。

## Consequences

Android 公告业务统一由 Go Core 提供，Core 失联时不会显示或写入旧 Rust 状态。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
