# Agent Note: Android 翻译接口校验移除 JNI Rust 回退

Status: implemented

## Problem

Android 翻译设置页的接口地址校验已经有 Go Core 的 `translation_endpoint_issue` 路径，但编辑校验仍直接调用 `NativeClient.translationEndpointIssue`。页面因此保留第二个业务 owner。

## Decision

编辑校验改为显式接收 `Context` 并调用 Go Core。Core 连接、协议或响应异常时沿用已有本地地址校验提示，不调用 JNI Rust。

## Alternatives considered

保留 JNI 调用可以在 Core 暂不可用时继续校验，但会让保存前校验与页面读取校验使用不同 owner。把地址规则复制到页面之外会产生新的规则副本，因此不采用。

## Consequences

Android 翻译设置页的接口地址校验只由 Go Core 提供共享结果，Core 不可用时仍保留现有本地安全校验。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
