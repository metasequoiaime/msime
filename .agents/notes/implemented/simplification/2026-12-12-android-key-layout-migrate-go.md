# Agent Note: Android 按键布局迁移动作移除 JNI Rust 回退

Status: implemented

## Problem

Android 按键布局旧设置迁移已经优先调用 Go Core 的 `migrate_android_key_layout`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.migrateKeyLayout`。迁移写入和修订号冲突处理因此可能由两个 owner 执行。

## Decision

迁移动作只接受 Go Core 的完整信封。Core 连接、协议或业务失败保留旧键并返回失败，下一次调用再试，不调用 JNI Rust。旧键删除、修订号重试和本机改动标记保持不变。

## Alternatives considered

保留 JNI 回退可以让升级迁移继续写入，但会绕过共享偏好锁内的迁移规则，破坏并发收敛。一次迁移所有文件和恢复入口会扩大行为变化，超出本片。

## Consequences

Android 按键布局迁移动作只有 Go Core 一个业务 owner。Core 不可用时不删除本机旧键、不写入共享偏好，后续调用继续重试。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
