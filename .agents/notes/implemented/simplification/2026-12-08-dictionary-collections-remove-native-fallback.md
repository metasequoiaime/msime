# Agent Note: 删除词库集合的 iOS Rust 原生回退

Status: implemented

## Problem

Go 已经实现 `dictionary_collections` 的集合文件、导入格式、第三方匹配、队列和同步编排，iOS 设置应用仍注入 `msime_client_dictionary_collections`，让完整请求绕过 Go。

## Decision

移除 `DictionaryCollectionsEngine` 依赖、iOS cgo 适配和设置 transport 注入字段。集合请求统一进入 Go，词库读写和维护仍通过显式的 `PersonalDictionaryEngine` 与维护租约边界完成，显式方法级 Rust 回退机制保留。

## Alternatives considered

继续注入原生完整请求可以覆盖 Go 尚未支持的宿主差异，但会使 iOS 永远绕过已实现的共享集合逻辑。把所有 Engine 行为复制到集合服务会突破现有引擎边界，因此继续复用窄的词库 Engine 接口。

## Consequences

iOS 与其他平台共用 Go 的集合请求校验、文件格式、导入和同步编排。词库算法和真正的引擎维护仍由注入的窄 Engine 负责。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。
