# Agent Note: Android 应用主题解析移除 JNI Rust 回退

Status: implemented

## Problem

Android 真实宿主的应用主题解析已经优先调用 Go Core 的 `resolve_app_theme`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.resolveAppTheme`。主题调色板因此可能由两个 owner 计算。

## Decision

带 `Context` 的应用主题解析只接受 Go Core 的完整信封。Core 连接、协议或业务失败返回空调色板，由调用方沿用既有不可用处理。应用主题解析不再保留无 `Context` 的 JNI 入口，键盘着色器和设置页都传入宿主 `Context`。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示主题，但会掩盖共享主题规则接线问题并造成平台间调色板分叉。把 Android 主题绘制和系统资源读取迁入 Go 会跨越原生 View 生命周期，超出本片。

## Consequences

Android 真实宿主的应用主题解析只有 Go Core 一个 owner。Core 不可用时主题调用方使用既有安全默认值，主题入口和调色板格式不变；删除了无调用方的 JNI 兼容入口。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
