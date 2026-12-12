# Agent Note: Android HostStore 主题移除无上下文 JNI 兼容入口

Status: implemented

## Problem

Android `HostStore` 的主题解析已经有带 `Context` 的 Go Core 路径，但类中仍保留没有仓库调用方的无上下文 `keyboardSkin` 重载。该重载继续调用 `NativeClient.resolveTheme` 和 `NativeClient.themeCatalog`，让设置页主题模块暴露第二个业务 owner。

## Decision

`HostStore` 只保留带 `Context` 的键盘皮肤解析入口。无上下文的键盘皮肤重载删除，设置页和预览页继续传入 `Context` 与缓存的应用主题种子。主题渲染、设计库读取和安全默认值保持原样。

## Alternatives considered

保留无上下文预览入口可以维持未发现的外部调用，但仓库内没有调用方，继续保留会让已迁移主题协议长期存在 JNI 回退。把主题渲染本身迁入 Go 会跨越 Android View 生命周期，超出本片范围。

## Consequences

Android 设置页的键盘皮肤解析只由 Go Core 提供主题结果。未来调用方必须提供宿主 `Context`，Core 不可用时沿用既有系统皮肤回退。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。

本片收窄 [Android 主题解析移除 JNI Rust 回退](2026-12-12-android-theme-go.md) 中保留的无上下文预览边界。
