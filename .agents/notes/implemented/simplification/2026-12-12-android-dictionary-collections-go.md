# Agent Note: Android 词库集合收窄 JNI Rust 回退

Status: implemented

## Problem

Android 词库集合页的普通集合读写、文本/SCEL 导入、社区安装、匹配和队列操作已经由 Go `dictionary_collections` 覆盖，但 helper 在 Core 连接失败或协议异常时仍把不需要 Engine 的请求交给旧宿主。个人词条队列另由 `personal_dictionary_request` 处理，本片移除其 JNI 回退。

## Decision

带 `Context` 的集合请求只接受 Go Core 的完整信封。普通集合操作、文本/SCEL 导入、社区安装、匹配、排队和刷新在 Core 不可用时返回 `collections_unavailable`。`synchronize` 以及 `format:"hans"` 的导入仍可回到 JNI Rust，因为它们需要个人词库 Engine 或汉字查码能力。个人词条队列的 `personal_dictionary_request` 不再回退。无 `Context` 的兼容入口保持原行为。

## Alternatives considered

删除所有 fallback 会同时迁移个人词库同步、汉字查码和 Engine 接线，超出本切片。保留所有操作的 fallback 则继续让纯文件集合事务跨语言切换，因此集合请求只保留明确依赖 Rust/Engine 的两类请求，个人词条队列单独收口。

## Consequences

Android 词库集合的纯 Go 操作在 Core 失联时不会静默切回 Rust，调用方得到可重试的不可用结果。同步和汉字导入仍保留宿主能力边界，等对应 Engine 接口迁移后可继续收窄。无设备验收结论，Android 全量编译仍受主线既有 Java 编译错误阻断。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
