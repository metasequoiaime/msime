# Agent Note: Android 词库请求移除 JNI Rust 回退

Status: implemented

## Problem

Android 词库集合页的带 `Context` 词库请求已经调用 Go Core 的 `dictionary` 路由，但 Core 连接失败或返回非信封时仍调用 `NativeClient.dictionary`。列表、浏览、导出、计数和词条修改因此可能在 Go 与 Rust 两个业务 owner 间切换。

## Decision

带 `Context` 的 `dictionary` 请求只接受 Go Core 的完整信封。Core 不可用时返回 `dictionary_unavailable`，由现有集合页失败处理保留重试机会，不再调用 JNI Rust。Android Go Core 启动时已经注入词库查询、计数、修改和个人词库 Engine。无 `Context` 的兼容入口保持原行为。

## Alternatives considered

保留 JNI 回退会让同一份 Android 词库状态在 Core 失联时切换 owner，并掩盖 Go Core 的 Engine 接线问题。把未迁移动作复制到 Java 会重新维护词库文件和 Engine 规则，因此不采用。

## Consequences

Android 真实词库集合请求只有 Go Core 一个业务 owner。Core 失联时调用方收到明确不可用错误，已保存的词库文件、同步队列和 Engine 处理规则不变。无设备验收结论，Android 全量编译仍受主线既有 Java 编译错误阻断。

## Verification

通过 `git diff --check` 和 `pnpm run verify-notes`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 全量编译或设备验收。
