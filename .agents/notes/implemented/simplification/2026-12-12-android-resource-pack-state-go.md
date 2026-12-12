# Agent Note: Android 资源包状态读取只走 Go Core

Status: implemented

## Problem

Android 设置页和后台任务的若干资源包状态查询仍调用 `ResourcePacks.pack(File, id)`。该无上下文入口直接使用 `NativeClient.resourcePacks`，而同一功能已有 Go `resource_packs` 路由和带 `Context` 的读取入口，运行时状态因此可能在 Go 与 Rust 两个 owner 间切换。

## Decision

能取得 Android `Context` 的资源包状态查询统一使用 `ResourcePacks.pack(Context, id)`，通过 Go Core 的 `resource_packs` 读取完整列表后选出目标包。启动引导的早期资源包收编和状态判断另由 [Bootstrap 资源包收编只走 Go Core](2026-12-12-android-bootstrap-resource-pack-adopt-go.md) 收窄；输入法本地语音运行库仍保留无上下文目录读取。

## Alternatives considered

保留无上下文查询可以继续复用 JNI，但会让设置页、后台任务和 OCR 入口与已迁移的列表入口拥有不同业务来源。一次性改写 Bootstrap 的早期资源收编流程会跨越宿主初始化和资源目录发布边界，因此拆为后续切片。

## Consequences

Android 运行时与 Bootstrap 的资源包状态读取只有 Go Core 一个业务 owner，Core 不可用时沿用现有空状态和失败日志处理。输入法本地语音运行库的无上下文目录读取属于兼容边界，不负责资源包状态事务。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译与设备验收仍受主线既有 Java 编译错误阻断，未据此宣称设备验证完成。
