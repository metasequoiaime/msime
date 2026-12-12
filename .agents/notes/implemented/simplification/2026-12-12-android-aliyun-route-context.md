# Agent Note: Android 阿里云候选翻译路由补齐 Context

Status: implemented

## Problem

Android 输入法的候选翻译路由方法已经接收 `Context`，但阿里云分支仍调用无上下文 `AliyunTranslationPolicy.route`。该分支会直接使用 JNI Rust 的配置校验，绕过 Go Core。

## Decision

候选翻译路由的阿里云分支改为调用带 `Context` 的 `route` 重载。其他用户服务和 AI 分支保持原有带上下文路径，无上下文重载仍只供兼容调用方。

## Alternatives considered

保留无上下文调用会让只有阿里云配置时路由 owner 与其他候选翻译不一致。删除所有策略兼容重载会扩大到 JVM 冒烟和未迁移的外部测试边界，因此不采用。

## Consequences

Android 输入法真实阿里云候选翻译路由统一由 Go Core 校验，Core 不可用时安全返回空路由。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
