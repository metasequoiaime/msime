# Agent Note: Android 背单词朗读移除 JNI Rust 回退

Status: implemented

## Problem

Android 背单词页的朗读按钮已经通过 `read_aloud_text` 调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.readAloudText`。同一个词头的朗读文本因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go Core 的接线问题也会被旧实现隐藏。

## Decision

背单词页只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都按没有可朗读文本处理，系统 `TextToSpeech` 的引擎检测、声音选择和播放仍由 Android 宿主负责，`NativeClient.readAloudText` 不再作为该入口的运行时回退。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示朗读按钮，但会让同一个词头在两个 owner 间切换并掩盖共享路由问题。把背单词页面的卡片状态和 Android 语音引擎一起迁入 Go 会跨越原生页面生命周期与平台 API 边界，超出本片范围。

## Consequences

Android 背单词朗读文本的业务来源固定为 Go Core。Core 不可用时不显示朗读按钮，重新进入页面可以重试；词书、复习进度和语音播放行为保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
