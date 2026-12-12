# Agent Note: Android 候选朗读文本移除 JNI Rust 回退

Status: implemented

## Problem

Android 键盘候选菜单的朗读文本已经通过 `read_aloud_text` 调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.readAloudText`。同一个候选的朗读判断因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go 路由接线问题也会被旧实现隐藏。

## Decision

候选朗读文本只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都按没有可朗读文本处理，现有 `CandidateManagementAction` 继续根据系统语音引擎能力决定是否显示菜单项。Android 系统 `TextToSpeech` 的连接和播放仍由宿主负责，`NativeClient.readAloudText` 不再作为该入口的运行时回退。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示朗读菜单，但会让同一请求在两个 owner 间切换并掩盖共享路由问题。把 Android 系统语音引擎连接和播放也迁入 Go 会跨越原生服务生命周期与平台 API 边界，超出本片范围。

## Consequences

Android 候选朗读文本的业务来源固定为 Go Core，Core 不可用时不显示朗读菜单项，返回候选菜单后可以再次请求。语音引擎选择、播放、停止和无障碍行为保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
