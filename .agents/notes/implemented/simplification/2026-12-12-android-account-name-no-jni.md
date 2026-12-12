# Agent Note: Android 账号昵称移除 JNI Rust 入口

Status: implemented

## Problem

Android 账号昵称校验已经由带 `Context` 的 `AccountNamePolicy.present` 调用 Go Core。无上下文重载没有仓库内调用方，却仍保留 `NativeClient.accountName` 及其 JNI 声明，继续暴露已迁移的 Rust owner。

## Decision

删除无上下文昵称校验重载和对应的 `NativeClient` JNI 导出。设置页与设备资料页继续使用带 `Context` 的 Go Core 路径。

## Alternatives considered

保留无调用方的 JNI 重载可以给仓库外旧调用方留下接口，但 Android 产品调用图已经不需要它，继续保留会让 owner 边界不清晰。因此不保留。

## Consequences

Android 账号昵称校验只保留 Go Core 入口。设备资料与设置页的调用方式不变。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、定向静态路由脚本、`python3 scripts/test-go-no-sqlite.py`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1` 和对应 `go vet`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
