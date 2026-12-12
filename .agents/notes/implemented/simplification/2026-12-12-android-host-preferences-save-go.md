# Agent Note: Android 宿主偏好写入移除 JNI Rust 回退

Status: implemented

## Problem

Android 设置应用的 `HostStore.savePreferences` 已经优先调用 Go Core 的 `save_preferences`，但 Core 连接失败、协议异常或非信封响应时仍把同一份 CAS 写入请求交给 `NativeClient.savePreferences`。这会让共享偏好写入在两个 owner 间切换，也可能把接线问题隐藏成成功。

## Decision

`HostStore.savePreferences(Context, ...)` 只接受 Go Core 的完整信封；业务失败和连接/协议异常都返回原有的 `null` 失败结果，不再调用 JNI Rust。成功写入后继续由 Android 标记设置同步脏状态，修订号、文档格式和 CAS 语义不变。

## Alternatives considered

保留 JNI 回退可以兼容 Core 暂时未启动的旧宿主，但会在一次编辑中使用两个实现争抢同一偏好锁，并掩盖 Go Core 接线问题。把输入法进程的独立保存 helper 同时收口会跨越另一个线程和生命周期边界，因此不纳入本片。

## Consequences

Android 设置页通过 `HostStore` 写偏好时只有 Go Core 一个业务 owner；Core 不可用时用户看到既有的保存失败状态，可以稍后重试。输入法进程的独立保存路径保持现有行为。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
