# Agent Note: Android 打字统计移除 JNI Rust 回退

Status: implemented

## Problem

Android 设置页 `HostStore.statisticsValue` 已经优先调用 Go Core 的 `typing_statistics`，但连接失败或返回非信封时仍调用 `NativeClient.typingStatistics`。统计文档、授权和清理因此可能在两个实现之间切换。

## Decision

通过 `HostStore` 的带 `Context` 统计请求只接受 Go Core 的结果；业务失败、连接异常和协议异常都返回既有的空统计模型。输入法侧的独立记录队列和无上下文兼容入口不在本片中改变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时展示旧统计，但会隐藏 Go Core 的路由或依赖接线错误。把输入法记录写入路径同时迁移会改变异步队列和隐私门禁边界，超出本片。

## Consequences

Android 设置页统计读取、开关、保留期和重置动作只有 Go Core 一个业务 owner；Core 不可用时保持原有空结果，返回页面后可重试。统计文件格式和目录选择不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
