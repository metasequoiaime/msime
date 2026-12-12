# Agent Note: Android 语音文本规则移除 JNI Rust 回退

Status: implemented

## Problem

Android 本地语音识别的热词读取、热词纠错和数字规范化已经调用 Go Core，但带 `Context` 的真实路径在 Core 连接失败或返回非信封时仍调用 `NativeClient`。同一段识别文本因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go 路由接线问题也会被旧实现隐藏。

## Decision

带 `Context` 的 Android 语音文本规则只接受 Go Core 的结果。Core 不可用时，热词返回空列表，热词纠错和数字规范化返回原文本，保留这些步骤原有的最佳努力语义。无 `Context` 的兼容路径继续使用 JNI Rust，模型加载、音频处理和系统语音服务不在本片范围内。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续生成热词或改写文本，但会让同一识别请求在两个 owner 间切换并掩盖共享路由问题。把本地模型加载、音频缓冲和识别生命周期一起迁入 Go 会跨越 Android 原生模型目录、线程和麦克风边界，超出本片范围。

## Consequences

Android 真实语音识别请求的文本规则业务来源固定为 Go Core。Core 不可用时不会因为 Rust 兜底改变用户文本，识别仍按原始文本继续，后续会话可以重试。无 `Context` 的测试和兼容入口保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
