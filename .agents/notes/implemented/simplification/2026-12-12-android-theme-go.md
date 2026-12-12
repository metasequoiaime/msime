# Agent Note: Android 主题解析移除 JNI Rust 回退

Status: implemented

## Problem

Android 键盘和候选皮肤在带 `Context` 的调用中，Go Core 返回非信封或连接失败时仍调用 `NativeClient.resolveTheme`、`NativeClient.themeCatalog`。同一主题请求因此存在两个业务 owner。

## Decision

带 `Context` 的主题目录和主题解析只接受 Go Core 的完整信封。Core 不可用时返回既有无结果路径使用的错误信封，由调用方沿用系统主题或空目录。无 `Context` 的兼容预览入口保持不变。

## Alternatives considered

保留回退可以在 Core 暂时不可用时继续显示主题，但会掩盖主题解析 owner 已迁移到 Go 的边界。把 Android 主题渲染和资源读取一并迁入 Go 会跨越宿主资源与生命周期边界，超出本片。

## Consequences

Android 真实键盘主题、候选皮肤主题和设置页主题目录统一由 Go Core 提供。Core 不可用时使用系统主题或空目录，不再从 JNI Rust 读取另一份结果。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
