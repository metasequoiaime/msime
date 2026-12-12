# Agent Note: Android 汉字读音查询移除 JNI Rust 回退

Status: implemented

## Problem

Android 键盘手写结果的汉字读音查询已经通过 `CoreClientCalls.dictionaryHansEntries` 调用 Go Core 的 `dictionary_hans_entries`，但路由表此前仍把 Android 解析为 Rust，且 Core 连接失败或返回非信封时仍调用 `NativeClient.dictionaryHansEntries`。读音查询因此可能在 Go 与 Rust 两个 owner 之间切换。

## Decision

Android 的 `dictionary_hans_entries` 路由加入 Go Core。手写结果的读音查询只接受 Go Core 的完整信封。Core 连接、协议或业务失败沿用既有空字符串结果，不再调用 JNI Rust，手写状态和异步代次校验保持不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示读音，但会掩盖 Go Core 接线问题，并让词库资源读取在两个 owner 间切换。把 Android 手写候选展示和文本状态迁入 Go 会跨越键盘 View 和异步生命周期边界，超出本片。

## Consequences

Android 手写结果的汉字读音查询只有 Go Core 一个业务 owner。Core 不可用时不显示读音，键盘仍可继续显示手写候选，其他候选路径不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
