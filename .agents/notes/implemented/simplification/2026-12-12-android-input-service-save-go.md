# Agent Note: Android 输入法偏好写回移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入法主服务的多个偏好保存入口已经通过 `save_preferences` 调用 Go Core，但共享请求失败或返回非信封时仍调用 `NativeClient.savePreferences`。设置页和输入法进程因此可能对同一份偏好使用不同的业务 owner。

## Decision

`MSIMEInputService.savePreferencesCore` 只接受 Go Core 的完整信封，连接、协议或业务失败都返回 `null`，由各保存调用方沿用已有的失败提示和快照恢复逻辑。修订号比较、异步串行队列、键盘动画本地设置和共享偏好文档格式保持不变，不再调用 JNI Rust。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续写入，但会在一次编辑中使用两个实现争抢共享偏好锁，并掩盖 Go Core 接线问题。把所有偏好编辑状态和失败提示一起重写成 Go 页面会跨越 Android 键盘生命周期，超出本片范围。

## Consequences

Android 输入法主服务的偏好写回业务来源固定为 Go Core。Core 不可用时用户看到各入口已有的保存失败状态，当前快照会被保留，后续编辑可以重试。无上下文预览入口和其他宿主不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
