# Agent Note: Android 世界时钟移除 JNI Rust 回退

Status: implemented

## Problem

Android 添加城市页面的 `WorldClockCityActivity` 和键盘侧的 `ImeWorldClock` 已经优先调用 Go Core 的 `world_clock`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.worldClock`。世界时钟持久化和读取因此可能在 Go 与 Rust 两个 owner 之间切换。

## Decision

添加城市和键盘动作只接受 Go Core 的完整信封；Core 业务失败、连接异常或协议异常沿用现有 `world_clock_io` 失败提示，不再调用 JNI Rust。目录加载、城市选择和无上下文兼容入口不在本片中改变。

## Alternatives considered

保留 JNI 回退可以让旧宿主在 Core 未启动时继续使用世界时钟，但会隐藏 Go Core 的接线错误，并可能让两套锁看到不同的世界时钟状态。一次迁移目录、快照和所有兼容入口会跨越多个独立生命周期，超出本片。

## Consequences

Android 添加城市和键盘世界时钟动作只有 Go Core 一个业务 owner；Core 不可用时明确失败，用户可重试。世界时钟文件格式、城市目录和错误文案保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
