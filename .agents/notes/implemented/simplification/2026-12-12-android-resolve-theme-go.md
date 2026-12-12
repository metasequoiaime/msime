# Agent Note: Android 皮肤解析移除 JNI Rust 回退

Status: implemented

## Problem

Android 设置页带 `Context` 的 `HostStore.keyboardSkin` 已经把主题解析请求送到 Go Core 的 `resolve_theme`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.resolveTheme`。主题目录虽然已收口到 Go，解析结果却仍可能切回 Rust。

## Decision

带 `Context` 的主题解析只接受 Go Core 的完整信封；业务失败、连接异常或协议异常都返回既有的系统皮肤回退。无 `Context` 的预览入口继续使用旧宿主，皮肤库读取、主题选择和渲染不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示自定义主题，但会让目录与解析使用不同 owner，且隐藏 Go Core 接线错误。把无 `Context` 的预览一起迁移会改变 JVM 与键盘预览的独立边界，不纳入本片。

## Consequences

Android 设置页的主题解析业务只有 Go Core 一个 owner；Core 不可用时显示既有系统皮肤，返回设置页可重新尝试。主题文件格式和自定义皮肤库不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
