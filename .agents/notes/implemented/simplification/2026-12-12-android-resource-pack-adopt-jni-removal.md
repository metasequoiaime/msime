# Agent Note: Android 资源包收编移除 JNI 入口

Status: implemented

## Problem

Android 资源包收编已经由带 `Context` 的 `ResourcePacks.adopt` 调用 Go Core，但 `ResourcePacks.adopt(File, ...)` 和 `NativeClient.resourcePackAdopt` 仍保留无上下文 JNI Rust 入口。仓库内没有调用方，接口继续暴露会让资源包收编 owner 看起来仍可切回 Rust。

## Decision

删除无上下文 `ResourcePacks.adopt(File, ...)`、`NativeClient.resourcePackAdopt` 及其 JNI 声明。Bootstrap 的全部收编调用继续使用带 `Context` 的 `resource_pack_adopt`，资源包状态的无上下文读取和本地语音运行库兼容路径不在本片改动。

## Alternatives considered

保留无上下文方法可以给旧外部调用方留 ABI，但它们不属于仓库内 Android 产品调用图，继续保留只会延长已迁移 owner 的 JNI 暴露。删除 `ResourcePacks.list(File)` 等本地语音状态读取会扩大到输入法运行库加载，超出本片范围。

## Consequences

Android 资源包收编不再有可调用的 JNI Rust 入口，Core 路径成为唯一收编实现。无上下文资源包状态读取仍保留明确的本地语音兼容边界。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。

本片延续 [Android 资源包操作移除 JNI Rust 回退](2026-12-12-android-resource-pack-ops-go.md) 的收窄，并删除其余无调用方的收编接口。
