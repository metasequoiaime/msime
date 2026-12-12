# Agent Note: Android 宿主偏好读取移除 JNI Rust 回退

Status: implemented

## Problem

Android 设置应用的 `HostStore.loadPreferences` 是所有设置页共享的偏好读取入口，但它在 Go Core 连接失败时仍调用 `NativeClient.loadPreferences`。虽然 Go Core 已实现 `load_preferences` 并覆盖 Android 路由，页面读取仍可能绕过 Go，导致同一份偏好文件由两个业务边界负责。

## Decision

`HostStore.loadPreferences(Context, ...)` 只调用 Go Core 的 `load_preferences`。成功或失败信封都由现有 `HostStore.value` 解析，Core 连接、协议或业务失败统一返回原有的 `null` 不可用结果；不再调用 JNI Rust。无 `Context` 的旧预览入口和其他尚未迁移的读写动作不在本切片中。

## Alternatives considered

保留 Core 不可用时的 JNI 回退可以让旧宿主继续工作，但会使设置页在 Core 接线错误时静默切换 owner，并与已经接入 Go 的其他 Android 页面产生不一致。把保存、主题解析和所有偏好消费者一起一次迁移会扩大到多个独立的修订号和界面错误边界，因此先收口共享读取入口。

## Consequences

Android 设置页通过 `HostStore` 读取共享偏好时只有 Go Core 一个业务 owner，失败仍表现为既有的空快照和不可用状态。偏好文件格式、修订号和写入流程不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
