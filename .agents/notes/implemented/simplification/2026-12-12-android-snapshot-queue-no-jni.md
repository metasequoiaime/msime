# Agent Note: Android 快照队列移除无上下文 JNI 入口

Status: implemented

## Problem

Android 快照队列的状态、旧队列转换、排队和取消已经有带 `Context` 的 Go Core 路径，但类中仍保留无上下文方法，直接调用 `NativeClient.snapshotQueue`。仓库产品调用方全部已提供 `Context`，这些方法只会暴露一条无法观测的 Rust 业务入口。

## Decision

删除无上下文的 `read`、`importAndroidV1`、`enqueue`、`cancel`、`process` 和底层 `call`。状态、转换、排队和取消只经带 `Context` 的 Go Core。`process` 仍在 Core 失败时保留 Rust Engine 回退，因为它负责模型准备和快照激活，属于尚未迁移的能力边界。

## Alternatives considered

保留无上下文入口可以给未知外部调用方留兼容面，但仓库内没有调用方，继续保留会让状态事务绕过 Go Core。删除 `process` 的 Engine 回退会同时迁移本地词库激活和资源准备，超出本片范围。

## Consequences

Android 快照队列的状态和文件事务只有 Go Core 一个业务 owner。输入法空闲时的 Engine 激活继续使用明确保留的 Rust 能力，其他调用方不能再直接绕过 Core。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
