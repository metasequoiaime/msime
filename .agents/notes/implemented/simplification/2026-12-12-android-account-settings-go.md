# Agent Note: Android 设置文档移除 JNI Rust 回退

Status: implemented

## Problem

Android 云同步设置文档导入和导出已经有 Go Core 的 `account_settings_apply`、`account_settings_export` 路由，但失败时仍调用 JNI Rust。

## Decision

两个带 `Context` 的设置文档操作只接受 Go Core 的完整信封。Core 不可用时继续抛出 `IOException`，让现有备份恢复和导出错误处理接管。无上下文兼容入口不在本片修改。

## Alternatives considered

保留回退会让设置文档的修订和 Android 本地字段在两个实现间切换。把本地反馈、皮肤库和设置应用逻辑迁移进 Go 超出本片，因此只收口调用边界。

## Consequences

Android 设置文档的导入导出统一由 Go Core 负责，Core 失联时不会写入或导出旧 Rust 结果。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
