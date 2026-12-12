# Agent Note: Android 资源包取消只走 Go Core

Status: implemented

## Problem

Android 资源包安装已经由 Go `resource_pack_install` job 执行，但当没有本地活动 job 时，取消入口仍调用 `NativeClient.resourcePackCancel`。取消请求因此可能落到 Rust，而安装状态和续传目录由 Go 维护。

## Decision

资源包取消统一通过 Go `resource_pack_cancel`。有活动的 Go job 时继续直接取消该 job；没有活动 job 时由带 `Context` 的 Android 入口发送 Go Core 请求。Core 连接或协议失败不切换 JNI Rust，保留当前下载状态，后续状态刷新和用户重试继续按现有流程处理。本地语音模型取消仍使用它自己的 `voice_local_model_cancel` 边界。

## Alternatives considered

保留 JNI 取消可以在 Go Core 暂时不可用时立即设置 Rust 侧取消标记，但会让同一资源包的安装和取消由不同 owner 管理。把资源包安装 job 和通知服务一起重写会扩大异步生命周期与设备验证范围，因此继续作为后续独立切片。

## Consequences

Android 资源包的取消信号只有 Go Core 一个持久化业务 owner，活动 job 的即时取消语义保持不变。Core 暂时不可用时不会伪造取消成功，也不会删除或改写续传文件；用户可等待状态刷新后再次操作。UI 调用方、前台服务超时和重排后台任务都传入 `Context`，本地模型路径不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译与设备验收仍受主线既有 Java 编译错误阻断，未据此宣称设备验证完成。
