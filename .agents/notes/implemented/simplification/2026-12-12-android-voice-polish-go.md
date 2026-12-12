# Agent Note: Android 润色状态移除 JNI Rust 回退

Status: implemented

## Problem

Android 润色设置状态已经由 Go Core 的 `mobile_voice_polish_status` 提供，但 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的润色状态只接受 Go Core 的完整信封。Core 不可用时返回空状态，由页面沿用现有无状态处理。

## Alternatives considered

保留回退会让同一设置状态存在两个业务 owner。迁移润色请求和宿主网络行为超出本片。

## Consequences

Android 润色设置状态统一由 Go Core 决定，Core 暂时不可用时不会显示旧 Rust 的过期状态。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
