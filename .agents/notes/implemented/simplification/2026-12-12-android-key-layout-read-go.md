# Agent Note: Android 按键布局迁移移除 JNI Rust 偏好读取回退

Status: implemented

## Problem

Android 按键布局旧设置迁移在读取共享偏好时已经优先调用 Go Core 的 `load_preferences`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.loadPreferences`。迁移判断因此可能基于 Rust 读取的共享偏好继续删除本机旧键。

## Decision

迁移读取共享偏好只接受 Go Core 的完整信封。Core 连接或协议失败时立即保留旧键并返回失败，下一次迁移再试，不调用 JNI Rust。迁移动作、修订号重试和旧键删除条件不在本片改变。

## Alternatives considered

保留 JNI 回退可以让升级迁移在 Core 暂时不可用时继续，但会让迁移判断绕过共享偏好 owner，可能把未确认的旧值写入共享文档。一次迁移动作和读取路径一起改会扩大并发与恢复行为的验证范围，超出本片。

## Consequences

Android 按键布局迁移的共享偏好读取只有 Go Core 一个 owner。Core 不可用时旧本机键保留，后续调用继续重试，不改变用户设置。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
