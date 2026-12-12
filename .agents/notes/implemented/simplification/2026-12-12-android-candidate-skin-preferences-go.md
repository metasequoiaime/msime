# Agent Note: Android 候选皮肤偏好移除 JNI Rust 回退

Status: implemented

## Problem

Android 候选皮肤的带 `Context` 路径已经通过 Go Core 读取主题和图片资源，但偏好读取在 Core 连接失败或返回非信封时仍调用 `NativeClient.loadPreferences`。候选皮肤解析因此可能在 Go 与 Rust 两个业务 owner 之间切换，也会掩盖 Core 接线问题。

## Decision

带 `Context` 的候选皮肤偏好读取只接受 Go Core 的完整信封。Core 失败返回不可用信封，让现有解析流程恢复安全配色并等待下一次重读。无 `Context` 的测试和兼容入口继续保留 `NativeClient.loadPreferences`，候选皮肤资源的同类边界沿用[候选皮肤画布迁移笔记](2026-12-12-android-candidate-skin-go.md)。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续读取偏好，但会让同一份偏好在两个 owner 间切换并隐藏共享路由故障。把 Android 偏好文件和候选皮肤解析整体迁入 Go 会跨越宿主缓存、文件时间戳和 Android 图片生命周期，超出本切片范围。

## Consequences

真实 Android 键盘的候选皮肤偏好、主题解析和资源查询只由 Go Core 提供业务结果。Core 不可用时沿用现有失效处理，不再执行 Rust 偏好读取。无上下文兼容入口和 Android 宿主的缓存、配色回退保持不变。设备验收仍受主线既有 Android Java 编译错误影响。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
