# Agent Note: iOS 个人词库同步队列迁到 Go

Status: implemented

## Problem

iOS 的 `personal_dictionary_sync` 仍把完整请求交给 `msime_client_personal_dictionary_sync`。Go 已经拥有同步状态文件、分页、失败重试和批处理逻辑，但 iOS 没有 `PersonalDictionaryEngine` 与维护租约适配，导致这套逻辑无法复用。

## Decision

iOS `cgoTransport` 注入 `PersonalDictionaryEngine`，通过现有 `msime_client_dictionary` ABI 执行列表、编辑和重置。`AcquireMaintenanceLease` 提供进程内批处理边界，实际词库独占权仍由每次 Engine 请求取得。iOS 不再注入 `PersonalDictionarySyncEngine`，`personal_dictionary_sync` 由 Go 处理。同步状态、队列和错误转换由 Go 持有，词库格式、校验和文件访问继续由 Rust Engine 持有。

## Alternatives considered

继续调用完整同步 ABI可以保留一次性原子编排，但 Go 的队列状态无法覆盖 iOS。把同步文件和 Engine 规则复制进 Swift 或 Go 会产生第二份词库 owner，因此只增加窄 Engine 适配。新增专用 C 同步导出会保留完整 Rust 编排边界，没有采用。

## Consequences

iOS 个人词库同步现在复用共享 Go 队列实现，失败请求的重试和状态文件行为与桌面一致。每个词条写入仍由 `msime_client_dictionary` 获取 Engine 维护权，词库忙时 Go 保留队列并返回可重试错误。完整 `msime_client_personal_dictionary_request` 继续负责移动端导入队列和快照动作。

## Verification

- `go test ./core/svc ./apps/settings-nsgo/internal/rust -count=1`
- `go vet ./core/svc ./apps/settings-nsgo/internal/rust`
- `python3 scripts/test-go-no-sqlite.py`
- `pnpm run verify-notes`
- `git diff --check`

iOS 宿主链接需要 `libmsime_engine`，本机未进行真机或模拟器验收。
