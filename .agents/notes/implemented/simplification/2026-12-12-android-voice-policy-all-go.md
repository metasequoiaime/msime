# Agent Note: Android 语音策略完整移除 JNI Rust 回退

Status: implemented

## Problem

Android 语音策略的凭据校验、接口地址校验和运行状态查询已经有 Go Core 路由，但带 `Context` 的入口在 Core 返回无效结果或连接失败时仍会调用 JNI Rust。

## Decision

三类带 `Context` 的策略入口只接受 Go Core 的完整信封。Core 不可用时分别返回拒绝保存、接口暂不可用和无状态结果。无 `Context` 的兼容入口保持原状。

## Alternatives considered

保留 JNI 回退会让同一设置页继续存在两个规则 owner。迁移 Android 宿主语音行为超出本片，继续保留兼容入口是为了限制变更范围。

## Consequences

Android 语音策略的真实业务来源统一为 Go Core，Core 暂时不可用时不会继续用旧 Rust 规则判断凭据、接口或状态。

后续兼容入口收窄见[Android 语音策略兼容入口收窄](2026-12-12-android-voice-policy-compat-go.md)。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
