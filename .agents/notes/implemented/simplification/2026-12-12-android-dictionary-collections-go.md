# Agent Note: Android 词库集合收窄 JNI Rust 回退

Status: implemented

## Problem

Android 词库集合页的普通集合读写、文本/SCEL 导入、社区安装、匹配和队列操作已经由 Go `dictionary_collections` 覆盖，但 helper 在 Core 连接失败或协议异常时仍把不需要 Engine 的请求交给旧宿主。个人词条队列另由 `personal_dictionary_request` 处理，本片移除其 JNI 回退。

## Decision

带 `Context` 的集合请求只接受 Go Core 的完整信封。普通集合操作、文本/SCEL 导入、社区安装、匹配、排队、刷新、`synchronize` 和 `format:"hans"` 的导入在 Core 不可用时都返回 `collections_unavailable`。Android Go Core 启动时已经注入同一进程的个人词库 Engine 和汉字查码 Engine，因此这些操作不再需要 JNI Rust 回退。个人词条队列的 `personal_dictionary_request` 不再回退。无 `Context` 的兼容入口保持原行为。

## Alternatives considered

保留 fallback 会继续让集合事务在 Core 失联时切换到另一套实现，并掩盖 Android Go Core 已有的 Engine 接线问题，因此不采用。无 `Context` 的兼容入口仍保留给没有 Core 连接的旧调用方。

## Consequences

Android 词库集合的所有带 `Context` 操作在 Core 失联时不会静默切回 Rust，调用方得到可重试的不可用结果。同步和汉字导入由 Go Core 复用已注入的 Engine 完成。无设备验收结论，Android 全量编译仍受主线既有 Java 编译错误阻断。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
