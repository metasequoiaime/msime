# Agent Note: Android 候选释义移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入会话的候选释义查询已经接入 Go Core，但 Core 返回错误信封时仍调用 `NativeClient.candidateGlosses`。Core 已连接时，释义查询因此还可能绕过 Go owner 使用 JNI Rust。

## Decision

输入会话使用 Go Core 时，候选释义只接受 Core 的回答。Core 不可用时仍由会话建立阶段选择既有 JNI 引擎；Core 已连接后的错误直接返回统一不支持信封。

## Alternatives considered

保留错误回退可以在 Core 查询失败时继续显示释义，但会隐藏 Core 配置或协议错误，并使一个输入会话存在两个业务 owner。因此不保留该回退。

## Consequences

Go Core 成为已连接输入会话的候选释义唯一业务 owner。Core 查询失败时面板按既有空结果逻辑处理，Core 未启动时仍保留会话级 JNI 兼容边界。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、定向路由脚本、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
