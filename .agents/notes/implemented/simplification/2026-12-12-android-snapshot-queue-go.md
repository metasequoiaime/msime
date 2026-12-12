# Agent Note: Android 快照队列收窄 Rust 回退

Status: implemented

## Problem

Android 快照队列的 Go `snapshot_queue` 路由已经覆盖状态读取、旧队列导入、排队和取消，但 Java helper 在 Core 连接失败或协议异常时把所有操作都交给 `NativeClient.snapshotQueue`。无须 Engine 的队列状态可能因此在 Go 与 Rust 两个 owner 间切换。

## Decision

带 `Context` 的 Android 快照队列操作只接受 Go Core 的完整信封。`state`、`import_android_v1`、`enqueue` 和 `cancel` 在 Core 不可用时直接返回 `snapshot_unavailable`。`process` 仍允许回到 JNI Rust，因为它需要 Rust Engine 完成词库快照准备和激活。无 `Context` 的兼容测试入口保持原 JNI 行为。

## Alternatives considered

删除 `process` 的 Rust 回退会同时迁移 Android 的 Engine 准备、文件激活和会话时序，超出这条无状态边界。保留全部操作的回退则继续让 Go 已覆盖的状态和队列事务在两个 owner 间切换，因此只保留 `process` 的宿主能力边界。

## Consequences

Android 快照状态、导入、排队和取消的业务 owner 固定为 Go Core，Core 失联时调用方得到明确不可用错误。快照处理仍可使用 Rust Engine，避免伪造未完成的准备和激活能力。无设备验收结论，Android 全量编译仍受主线既有 Java 编译错误阻断。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
