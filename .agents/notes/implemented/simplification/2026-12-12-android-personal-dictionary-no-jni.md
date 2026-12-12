# Agent Note: Android 个人词条队列移除 JNI Rust 回退

Status: implemented

## Problem

Android 词库集合页的个人词条队列已经调用 Go Core 的 `personal_dictionary_request`，但 Core 连接失败或响应不是完整信封时仍调用 `NativeClient.personalDictionaryRequest`。同一个队列的锁、合并和同步状态因此可能在两个业务 owner 间切换。

## Decision

个人词条队列只接受 Go Core 的完整信封。Core 不可用时返回结构化失败响应，由页面继续显示原有失败状态。需要 Rust/Engine 的词库集合同步和汉字词表导入保持独立的兼容边界，不在本片修改。

## Alternatives considered

保留个人词条 JNI 回退可以在 Core 暂时不可用时继续排队，但会掩盖共享路由问题并让队列锁跨 owner 竞争。把同步和汉字导入一起删除会越过仍依赖 Engine 的边界，因此不采用。

## Consequences

Android 个人词条队列的业务来源固定为 Go Core。Core 不可用时不会写入旧 Rust 队列，调用方沿用既有失败提示，用户可以稍后重试。随后 Android 的完整 `personal_dictionary_request` 路由也由[Android 个人词库请求改走 Go Core](../architecture/2026-12-13-android-personal-dictionary-request-go-route.md)补齐，移动端 reset 的不可用边界保持不变。词库集合同步和汉字导入的现有兼容入口保持不变。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
