# Agent Note: Android 插件商店移除 JNI Rust 回退

Status: implemented

## Problem

Android 插件商店的目录、编辑、保存和删除操作已经有 Go Core 的 `plugins` 路由，但统一调用层在 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

插件商店带 `Context` 的调用只接受 Go Core 的完整信封。Core 不可用时返回现有 `storage` 失败，不切换到 JNI Rust。

## Alternatives considered

保留回退会让插件目录和安装状态在两个实现间切换。把插件校验和安装逻辑复制到 Java 会产生新的 owner，因此不采用。

## Consequences

Android 插件商店业务统一由 Go Core 提供，Core 失联时页面沿用已有存储失败处理。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
