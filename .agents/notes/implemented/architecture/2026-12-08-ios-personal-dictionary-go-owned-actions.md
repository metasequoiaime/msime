# Agent Note: iOS 个人词库已迁移操作先走 Go

Status: implemented

## Problem

iOS 的 `personal_dictionary_request` 虽然已经接入 Go 核心，但 `cgoTransport` 注入完整 `PersonalDictionaryRequestEngine` 后，所有请求都会在入口直接进入 `msime_client_personal_dictionary_request`。这样 Go 已经实现的队列导入、队列编辑、文本导入、失败重试、失败清除、导出和更新状态仍无法在 iOS 生效，迁移边界只停留在桌面。

## Decision

`personalDictionaryRequestCall` 先解析请求并执行 Go 已持有状态的操作。`updates`、`import_personal`、`queue_edit`、`import`、`retry`、`dismiss_failure` 和 `export` 在请求字段满足既有 Go 契约时直接返回 Go 结果。格式不完整、路径不合法或 Go 解析无法处理的请求继续调用 `PersonalDictionaryRequestEngine`，保留移动端旧校验和规范化语义。列表、编辑、重置、学习记录、快照以及其他未迁移动作继续使用原生 Engine 回退。

## Alternatives considered

直接删除 iOS 的 `PersonalDictionaryRequestEngine` 可以一次移除完整请求 ABI，但列表、编辑、重置和移动端队列应用仍需要原生 Engine，复制这些词库文件、维护租约和快照语义会扩大迁移范围。继续让所有请求进入 Rust 可以避免路由判断，却使已完成的 Go 队列与导出实现无法覆盖 iOS，因此采用按操作收窄的入口。

## Consequences

iOS 设置请求中已经由 Go 持有的个人词库状态不再跨语言往返，Go 与桌面共用同一套队列文件、导出分页和错误边界。需要实时 Engine 词库或移动端快照状态的动作仍依赖原生回退，后续迁移可以继续按操作拆分，而不改变现有移动端 ABI。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `python3 scripts/test-go-no-sqlite.py`
- `pnpm run verify-notes`
- `git diff --check`
