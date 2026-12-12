# Agent Note: Android 云同步迁移辅助移除无上下文 JNI 入口

Status: implemented

## Problem

Android 自动云同步的生产路径已经通过带 `Context` 的 `cloud_sync` Go Core 路由运行，但旧状态迁移和临时状态检查仍保留 `SyncSignals.call(String, ...)`、`markDirty(String, ...)`、`enabled(String)` 与 `RustCloudSync.importLegacy(String, ...)`。这些方法只被设备冒烟使用，却让测试辅助继续直接调用 Rust JNI。

此前的云同步业务收口见[Android 云同步移除 JNI Rust 回退](2026-12-12-android-cloud-sync-go.md)。本篇继续收窄该笔记保留的无上下文测试边界。

## Decision

同步信号的临时目录辅助方法改为显式接收 `Context`，通过 `CoreClientCalls.cloudSync` 访问 Go Core。旧状态迁移 `RustCloudSync.importLegacy` 同样接收 `Context`。设备冒烟继续使用临时状态目录和合成输入，但反射调用改走这些带上下文的 Go Core 辅助，不再调用无上下文 JNI。

生产的 `markDirty(Context, ...)`、`enabled(Context)` 和迁移顺序保持不变。`SyncSignals` 不再保留传入空上下文后调用 `NativeClient.cloudSync` 的分支。

## Alternatives considered

保留无上下文辅助可以少改设备测试，但会让同一份迁移行为在生产和冒烟中使用不同 owner，也无法发现 Go Core 接线错误，因此不采用。把临时目录写入正式应用状态后复用无参数生产入口会污染设备状态并失去测试隔离，因此不采用。

## Consequences

Android 自动云同步的生产和设备测试 Java 路径都经过 Go Core，Core 失败时沿用既有空值和失败语义，不会静默切回 Rust。底层 JNI 导出和其他云同步业务仍保留，后续收编需单独核对真实调用者。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`、`python3 scripts/test-android-sync-signals-routing-policy.py` 和 `python3 scripts/test-android-cloud-sync-host-writes.py`。Android 全量编译和设备模拟器验收仍受当前环境缺少 `ANDROID_SDK_ROOT` 限制，未据此宣称设备验证完成。
