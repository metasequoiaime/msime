# Agent Note: Android 候选翻译移除无上下文 JNI 入口

Status: implemented

## Problem

Android 候选翻译已经有带 `Context` 的 Go Core 描述器和响应解析，但 `UserTranslationClient` 仍暴露无上下文构造器，并在自定义、小牛、腾讯、阿里云和 AI 路径中保留 `NativeClient` 分支。仓库内唯一构造调用已经传入宿主 `Context`。

## Decision

删除无上下文构造器和所有候选翻译 JNI 描述器、响应解析分支。候选翻译只通过 Go Core 完整信封构造请求并解析响应，Core 不可用时沿用空描述器、空译文、缓存和退避行为。

## Alternatives considered

保留无上下文入口可以给旧测试留兼容面，但会继续让候选请求和解析绕过 Go Core。把网络传输本身迁入 Go 会越过 Android HTTP 传输和键盘异步生命周期边界，因此只收口共享请求与解析入口。

## Consequences

Android 真实键盘的候选翻译业务只有 Go Core 一个 owner。底层 HTTP 传输仍由 Java 搬运字节，网络失败和记忆退避语义不变。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
