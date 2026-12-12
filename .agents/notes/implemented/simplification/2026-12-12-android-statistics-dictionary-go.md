# Agent Note: Android 统计词条计数移除 JNI Rust 回退

Status: implemented

## Problem

Android 统计页的用户词条计数已经有 Go Core 的 `dictionary` 路由，但 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的词条计数只接受 Go Core 的完整信封。Core 不可用时返回空计数，沿用统计摘要的缺失数据处理。

## Alternatives considered

保留回退会让统计页读取与词库业务在两个 owner 间切换。把词库计数逻辑复制到 Java 会产生第二份实现，因此不采用。

## Consequences

Android 统计页的用户词条计数统一由 Go Core 提供，Core 失联时不会使用旧 Rust 结果。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
