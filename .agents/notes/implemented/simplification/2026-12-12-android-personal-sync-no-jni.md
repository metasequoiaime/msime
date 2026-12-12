# Agent Note: Android 输入法启动个人词库同步移除 JNI 回退

Status: implemented

## Problem

输入法启动前的个人词库同步已经调用 Go Core 的 `personal_dictionary_sync`，但 Core 返回无效信封时仍调用 `NativeClient.personalDictionarySync`。启动流程因此可能在两个 owner 间切换词库维护租约和待处理记录。

## Decision

启动同步只接受 Go Core 的完整信封。连接、协议或业务失败直接进入原有可选维护的异常处理，键盘继续启动并在下一次空闲周期重试，不再调用 JNI Rust。

## Alternatives considered

保留 JNI 回退可以在 Core 失联时继续同步，但会掩盖路由问题并让同一份词库状态跨 owner 竞争。把词库维护和键盘启动生命周期整体迁移会扩大范围，因此只收口调用边界。

## Consequences

Android 输入法启动时个人词库同步只有 Go Core 业务 owner。Core 暂不可用时保持原有“同步可选、键盘继续启动”的行为。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
