# Agent Note: Android 主题目录移除 JNI Rust 回退

Status: implemented

## Problem

Android 设置页带 `Context` 的 `HostStore.themeCatalog` 已优先调用 Go Core 的 `theme_catalog`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.themeCatalog`。主题目录因此可能由 Rust 旧入口回答，隐藏 Go Core 的接线问题。

## Decision

`HostStore.themeCatalog(Context)` 只接受 Go Core 的结果；业务失败、连接异常或信封无效都返回原有的空主题列表。无 `Context` 的预览入口保持旧宿主兼容路径，主题解析和自定义皮肤组合不在本片中改变。

## Alternatives considered

保留 JNI 回退可以在 Core 未启动时展示旧目录，但会让 Android 设置页在同一请求上切换业务 owner。把无 `Context` 的 JVM 预览也一并切换会影响测试和独立预览边界，超出本片。

## Consequences

Android 设置页的主题目录请求只有 Go Core 一个业务 owner；Core 不可用时显示既有的空目录状态，后续回到页面可重试。旧预览入口和主题文件格式保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
