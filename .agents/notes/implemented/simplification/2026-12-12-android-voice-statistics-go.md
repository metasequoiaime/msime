# Agent Note: Android 语音时长统计移除 JNI Rust 回退

Status: implemented

## Problem

Android 键盘语音入口的语音时长统计已经调用 Go Core 的 `typing_statistics`，但 Core 返回非信封时仍调用 `NativeClient.typingStatistics`。同一份统计状态因此可能在 Go 和 Rust 两个业务 owner 之间切换，Core 接线问题也会被旧实现隐藏。

## Decision

语音时长统计只提交给 Go Core。Core 返回错误、非信封或连接异常时忽略本次统计，保留原有的后台队列、隐私门禁、目录选择和不打扰用户的失败行为，不再调用 JNI Rust。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续记录语音时长，但会让同一目录的锁和统计文档在两个 owner 间切换并掩盖共享路由问题。把语音识别、贡献上传和时长统计一起迁入 Go 会跨越 Android 麦克风生命周期和隐私边界，超出本片范围。

## Consequences

Android 语音时长统计的业务来源固定为 Go Core。Core 不可用时本次时长不写入，后续语音会话可以再次尝试；语音识别结果、贡献上传和用户提示保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
