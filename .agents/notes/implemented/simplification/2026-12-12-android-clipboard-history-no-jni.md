# Agent Note: Android 剪贴板历史移除无上下文 JNI 入口

Status: implemented

## Problem

Android 剪贴板历史产品路径已经通过带 `Context` 的 `CoreClientCalls` 使用 Go Core，但 `ClipboardHistoryStore` 仍暴露无上下文构造器，并在 `send` 中调用 `NativeClient.mobileClipboardHistory`。设备导出冒烟也通过这个构造器直接走 JNI，验证没有覆盖产品路径。

## Decision

删除无上下文构造器和 `NativeClient.mobileClipboardHistory` 分支。设备导出冒烟改用 `ClipboardHistoryStore.forMode(Context, MAIN)`，其他设备测试本来就使用带 `Context` 的工厂。请求仍要求完整的 `mobile_clipboard_history` 信封，失败时沿用现有不可用错误。

## Alternatives considered

保留兼容构造器可以继续让测试直接访问 JNI，但会保留第二个业务 owner，并让设备验证绕过真实产品接线。没有必要的外部调用方或独立文件测试需要该入口，因此不保留。

## Consequences

Android 剪贴板历史的产品和设备验证路径统一由 Go Core 处理。目录隔离、JSON 解析、导出流程和失败提示保持不变；Core 不可用时不回退到 JNI Rust。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`python3 scripts/test-android-clipboard-history-json-policy.py`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
