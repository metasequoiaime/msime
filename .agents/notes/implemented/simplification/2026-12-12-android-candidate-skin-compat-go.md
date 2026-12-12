# Agent Note: Android 候选皮肤移除无上下文 JNI 兼容入口

Status: implemented

## Problem

Android 候选皮肤的真实输入法路径已经为偏好、主题、画布清单和图片资源传入 `Context` 并使用 Go Core，但 `CandidateSkinResolver` 和 `CandidateCanvasAssets` 仍保留没有仓库调用方的无上下文重载。这些重载直接调用 `NativeClient.loadPreferences`、`NativeClient.resolveTheme`、`NativeClient.skinPackage` 和 `NativeClient.skinResource`，会让候选皮肤模块继续暴露 Rust owner。

## Decision

候选皮肤解析器只接受带 `Context` 的读取和资源加载入口。无上下文重载及其 JNI 分支删除，Core 不可用时沿用现有不可用信封、宿主安全配色和单图跳过处理。缓存、文件戳、图片解码和候选布局不改变。

## Alternatives considered

继续保留无上下文入口可以给未来未知调用方留兼容面，但仓库内没有调用方，且它会继续暴露一条无法观测的 Rust 业务 owner。把候选皮肤图片解码也迁入 Go 会改变 Android 资源生命周期，超出本片范围。

## Consequences

Android 候选皮肤的偏好、主题和资源请求只由 Go Core 提供业务结果。无上下文测试或兼容调用将不再编译，调用方必须提供宿主 `Context`，Core 失败时继续使用既有安全回退。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。

本片收窄 [候选皮肤画布移除 JNI Rust 回退](2026-12-12-android-candidate-skin-go.md) 和 [候选皮肤偏好移除 JNI Rust 回退](2026-12-12-android-candidate-skin-preferences-go.md) 中保留的无上下文兼容边界。
