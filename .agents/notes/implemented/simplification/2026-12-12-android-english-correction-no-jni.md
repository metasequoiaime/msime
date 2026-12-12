# Agent Note: Android 英文边界纠错移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入会话的英文边界纠错已经接入 Go Core，但 Core 返回错误或调用协议异常时仍回退到 `NativeClient.englishCorrections`。同一个输入会话因此可能在 Go 与 JNI Rust 之间切换，掩盖 Core 路径问题。

## Decision

当输入会话使用 Go Core 时，英文边界纠错只接受 Core 的回答。Core 不可用时仍由会话建立阶段选择既有 JNI 引擎，Core 已连接后的错误直接返回既有不支持信封。无上下文 JNI 入口和 Core 不可用时的会话级兼容路径留给后续底层收编。

## Alternatives considered

保留按错误回退可以在 Core 查询失败时继续显示纠错，但会让已连接 Core 的输入会话绕过 Go owner，也会把真实的 Core 配置或协议问题隐藏起来。因此不保留该回退。

## Consequences

Go Core 成为英文边界纠错的唯一业务 owner。Core 查询失败时不再触发 JNI Rust 查询，输入服务按既有空结果逻辑继续处理。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、定向路由脚本、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
