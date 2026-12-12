# Agent Note: Android 资源包列表移除 JNI Rust 回退

Status: implemented

## Problem

Android 主进程的资源包状态列表已经通过 `resource_packs` 调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.resourcePacks`。同一个资源包目录状态因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go Core 的接线问题也会被旧实现隐藏。

## Decision

带 `Context` 的资源包列表只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都返回既有 `ResourcePacks.Failure`，由上层显示资源包不可用状态，不再调用 JNI Rust。无 `Context` 的兼容列表入口、安装、取消、删除和收编流程保持不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示资源包状态，但会让目录扫描和资源清单在两个 owner 间切换并掩盖共享路由问题。把资源包下载、进度通知和 Android 文件导入一起迁入 Go 会跨越前台服务、文件选择器和宿主生命周期边界，超出本片范围。

## Consequences

Android 主进程的资源包列表业务来源固定为 Go Core。Core 不可用时上层显示既有失败状态，重新进入页面可以重试；资源包锁文件、目录格式和安装边界不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
