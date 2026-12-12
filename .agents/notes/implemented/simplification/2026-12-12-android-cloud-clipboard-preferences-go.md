# Agent Note: Android 云剪贴板偏好移除 JNI Rust 回退

Status: implemented

## Problem

Android 打开云剪贴板中继时，带 `Context` 的偏好读取已经走 Go Core，但失败后仍从 JNI Rust 读取旧偏好快照。

## Decision

带 `Context` 的中继偏好读取只接受 Go Core 的完整信封。Core 不可用时返回 `invalid_response`，无上下文兼容入口保持不变。

## Alternatives considered

保留回退可能让打开的中继地址、账号或密钥绑定来自旧快照，与后续 Go Core 状态不一致。将偏好存储逻辑再迁移到 Java 没有必要，因此只收口读取边界。

## Consequences

Android 云剪贴板中继打开和当前配置核对统一由 Go Core 提供偏好快照，失联时明确失败。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
