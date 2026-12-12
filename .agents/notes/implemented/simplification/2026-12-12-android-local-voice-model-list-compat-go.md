# Agent Note: Android 本地语音模型列表移除 JNI 兼容入口

Status: implemented

## Problem

Android 本地语音模型的真实设置页已经通过带 `Context` 的 `LocalVoiceModels.list` 调用 Go Core 的 `voice_local_models`。类中仍保留没有仓库调用方的 `list(File)`，该入口直接调用 `NativeClient.voiceLocalModels`，让模型目录状态继续暴露第二个业务 owner。

## Decision

`LocalVoiceModels` 只保留带 `Context` 的列表入口。删除无 `Context` 的文件列表方法及其 JNI Rust 调用，Go Core 失败时沿用现有 `local_model_unavailable`。安装、取消、删除和设备底层合同不在本片修改。

## Alternatives considered

保留无 `Context` 方法可以给未知外部调用方留下兼容面，但仓库内没有调用者，且它会让模型状态绕过 Go Core。把安装、取消和删除一起收窄会扩大异步任务与文件权限的验证范围，因此不在本片处理。

## Consequences

Android 真实设置页和键盘侧模型列表只有 Go Core 一个业务入口。Core 不可用时显示既有不可用状态，已经安装的模型文件和安装任务边界保持不变。无 `Context` 的外部二进制调用若存在，将需要改为提供宿主 `Context`。

## Verification

通过 `python3 scripts/test-android-local-voice-model-list-routing-policy.py`、`git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
