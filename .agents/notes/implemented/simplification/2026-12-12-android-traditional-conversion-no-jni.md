# Agent Note: Android 简繁转换移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入会话的简繁转换已经接入 Go Core，但 Core 返回业务错误或协议异常时仍调用 `NativeClient.convertToTraditional`。Core 已连接时，候选和提交文本因此还可能绕过 Go owner 使用 JNI Rust。

## Decision

输入会话使用 Go Core 时，简繁转换只接受 Core 的成功值。Core 失败时保留原文，避免改变现有失败时的显示结果，不再发起第二次 JNI Rust 查询。Core 不可用时仍由会话建立阶段选择既有 JNI 引擎。

## Alternatives considered

保留 JNI 回退可以在 Core 转换失败时继续转换，但会隐藏 Core 配置或协议错误，并让一个输入会话存在两个业务 owner。直接返回空串会破坏现有失败时保留原文的行为，因此采用返回原文。

## Consequences

Go Core 成为已连接输入会话的简繁转换唯一业务 owner。Core 不可用或转换失败时，文本保持原样。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、定向路由脚本、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
