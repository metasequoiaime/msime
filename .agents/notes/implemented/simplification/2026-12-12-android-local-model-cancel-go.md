# Agent Note: Android 本地语音模型取消只走 Go Core

Status: implemented

## Problem

Android 本地语音模型安装已经由 Go `voice_local_model_install` job 执行，但没有活动 job 时，取消入口仍调用 `NativeClient.voiceLocalModelCancel`。模型安装和取消因此可能由不同 owner 管理。

## Decision

本地语音模型取消统一通过 Go `voice_local_model_cancel`。有活动的 Go job 时继续直接取消该 job，没有活动 job 时由带 `Context` 的 Android 入口发送 Go Core 请求。Core 连接或协议失败不切换 JNI Rust，保持当前模型下载状态，后续状态刷新和重试流程不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时立即发出取消标记，但会掩盖 Go job 的接线问题，并让模型续传状态在两个 owner 间切换。把模型下载、前台服务和取消通知一起重写会扩大异步生命周期范围，因此不采用。

## Consequences

本地语音模型的安装和取消信号都由 Go Core 持有。活动 job 的即时取消语义保持不变，Core 暂时不可用时不会伪造取消成功，也不会删除续传文件；用户可等待状态刷新后再次操作。资源包取消由相邻切片独立负责。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译与设备验收仍受主线既有 Java 编译错误阻断，未据此宣称设备验证完成。
