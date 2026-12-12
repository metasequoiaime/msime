# Agent Note: Android 开发者工具移除 JNI Rust 回退

Status: implemented

## Problem

Android 开发者页的恢复默认设置和诊断包已经有 Go Core 的 `restore_default_preferences`、`diagnostic_bundle` 路由，但失败时仍调用 JNI Rust。

## Decision

两个带 `Context` 的开发者工具只接受 Go Core 的完整信封。Core 不可用时沿用现有重置失败和诊断包不可用处理。

## Alternatives considered

保留回退会让设置修订和诊断数据来源在两个实现间切换。把本地 Android 设置写回和日志收集迁入 Go 会扩大宿主边界，因此只收口调用层。

## Consequences

Android 开发者工具统一由 Go Core 负责，Core 失联时不会使用旧 Rust 结果继续改写设置或打包诊断数据。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
