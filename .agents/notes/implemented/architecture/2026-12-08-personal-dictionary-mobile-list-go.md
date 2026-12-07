# Agent Note: 移动个人词库列表状态走 Go

Status: implemented

## Problem

移动端 `personal_dictionary_request` 的 `list` 只更新共享个人词库队列里的请求页游标并返回缓存页，不需要 Engine。此前该动作仍经完整 Rust 个人词库 ABI，Go 状态文件无法成为列表 owner。

## Decision

`PersonalDictionaryStore` 新增 `RequestPage`，在共享锁内记录 offset、kind、query 和刷新代次。移动 `list` 从同一状态返回缓存词条、待处理数、快照元数据和失败请求。键盘后续同步仍负责用 Engine 刷新缓存页。桌面无 `preferences_directory` 的列表继续使用 Engine 查询。

## Alternatives considered

让列表直接读取 Engine 会绕过移动端队列缓存和键盘刷新协议。复制一套只读状态文件会产生第二份状态 owner，因此复用现有 Go Store 并保持 Engine 刷新时序。

## Consequences

iOS 移动列表请求不再调用完整个人词库 ABI，页面看到的状态与导入、编辑、失败重试共用同一份 Go 队列文件。真实词库页仍由后续同步动作刷新。

## Verification

- `go test ./core/dictionary/personal ./core/svc -count=1`
- `go vet ./core/dictionary/personal ./core/svc`
- `python3 scripts/test-go-no-sqlite.py`
- `git diff --check`
