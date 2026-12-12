# Agent Note: Android 背单词页面移除 JNI Rust 回退

Status: implemented

## Problem

Android 背单词页面的状态、作答和导入已经通过 `vocabulary_review` 调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.vocabularyReview`。同一次操作因此可能在 Go 和 Rust 两个业务 owner 之间切换，旧入口还会掩盖 Go Core 接线或协议问题。

## Decision

带 `Context` 的 Android 背单词页面只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都进入页面原有的不可用状态，页面重新加载时可以重试。无 JNI 兼容入口保留在 `NativeClient` 中供其他未迁移调用者使用，页面不再把它作为运行时回退。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续使用背单词，但会让状态和进度在两个 owner 之间切换，并隐藏共享路由问题。把页面展示、文件选择和 Android 生命周期一起迁入 Go 会跨越原生 UI 与平台 API 边界，超出这条切片范围。

## Consequences

Android 背单词页面的词书列表、复习排程、作答、导入、删除和重置都固定由 Go Core 提供业务结果，页面继续负责请求组装、模型解析、文件选择和提示。Core 不可用时不再执行 Rust 业务，用户看到原有不可用提示，下一次进入页面或重新加载可以重试。设备验收仍受主线既有 Android Java 编译错误影响。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
