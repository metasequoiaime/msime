# Agent Note: iOS 词典查询复用 Go Query Engine

Status: implemented

## Problem

iOS 的 `dictionary` 读取动作即使已有 Go 的分页、筛选和导出逻辑，仍因只注入 `DictionaryRequestJSONEngine` 而把完整请求交给 Rust。Go 无法统一处理列表、浏览和导出结果的来源与错误边界。

## Decision

iOS 注入 `DictionaryRequestEngine` 窄适配。适配器将 Go `query.Reader` 的 personal、table、resource 和 export 请求转换为已有 `msime_client_dictionary` 动作并转换原始页。Go 查询层负责列表、浏览、导出和筛选，`count` 暂留完整 JSON ABI，因为其全量扫描口径需要额外的 `export_all` Engine 操作。

## Alternatives considered

继续所有读取使用完整 JSON ABI 会保留 Go 查询逻辑无法覆盖 iOS 的边界。复制 Rust 词库查询规则会产生第二份 owner，因此复用已有只读 ABI 做窄页适配。一次迁移 count 会扩大全量学习记录和资源词典语义，本片保持其原有边界。

## Consequences

iOS 的列表、浏览和导出请求现在经过 Go 查询层，底层词库读取仍由 Rust Engine 完成。计数和其他未迁移动作继续使用原生 JSON 入口，后续可单独处理。

## Verification

- `go test ./core/svc ./apps/settings-nsgo/internal/rust -count=1`
- `go vet ./core/svc ./apps/settings-nsgo/internal/rust`
- `python3 scripts/test-go-no-sqlite.py`
- `pnpm run verify-notes`
- `git diff --check`
