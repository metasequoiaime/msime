# Agent Note: Android 输入法触控板偏好移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入法进程的触控板设置面板已经通过 `load_preferences` 和 `save_preferences` 调用 Go Core，但 Core 连接失败、协议异常或返回非信封时仍调用 `NativeClient.loadPreferences` 和 `NativeClient.savePreferences`。同一份偏好读写因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go Core 的接线问题也会被旧实现隐藏。

## Decision

触控板设置面板只接受 Go Core 返回的完整信封。读取或保存请求失败时沿用原有的空结果和「触控板设置未能保存，请重试」提示，不再调用 JNI Rust。触控板开关、修订号比较、共享偏好目录和异步串行队列保持不变。设置应用共享入口的收口见 [`2026-12-12-android-host-preferences-load-go.md`](2026-12-12-android-host-preferences-load-go.md) 与 [`2026-12-12-android-host-preferences-save-go.md`](2026-12-12-android-host-preferences-save-go.md)。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续读写触控板开关，但会在一次编辑中使用两个实现争抢共享偏好锁，并掩盖 Go Core 接线问题。把输入法进程的全部偏好消费者一次迁移会跨越多个异步生命周期和独立失败提示边界，超出本片范围。

## Consequences

Android 输入法触控板设置面板的偏好读写业务来源固定为 Go Core。Core 不可用时用户看到既有的不可用或保存失败状态，可以稍后重试。输入法主服务其他偏好保存 helper、设置应用无上下文预览入口和偏好文件格式保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
