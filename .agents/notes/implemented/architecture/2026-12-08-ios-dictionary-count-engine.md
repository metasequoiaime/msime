# Agent Note: iOS 词典计数复用 Go 窄 Engine

Status: implemented

## Problem

#813 已将 iOS 的列表、浏览和导出接入 Go Query Engine，但 `dictionary` 的 `count` 仍通过完整 JSON ABI。它不应重复使用分页查询，因为 Rust 的 count 还包含 `export_all` 和学习记录口径。

## Decision

新增 `DictionaryCountEngine` 窄接口。Go 保留 count 的 HostOptions、动作校验和错误边界，iOS 适配器把完整 `{options, action}` 交给现有 `msime_client_dictionary` 并返回原始 envelope。count 不复用 `query.Engine` 的分页实现。

## Alternatives considered

用分页查询替代 count 会改变 `user_only`、学习记录和完整扫描的统计口径。继续让完整 dictionary JSON 处理 count 会保留不必要的 Go 路由缺口，因此只增加一个专用窄接口。

## Consequences

iOS 的 count 请求经过 Go dictionary 路由，底层统计规则仍由 Rust Engine 维护。列表、浏览和导出继续使用 Query Engine，其他完整 dictionary 动作不变。

## Verification

- `go test ./core/svc ./apps/settings-nsgo/internal/rust -count=1`
- `go vet ./core/svc ./apps/settings-nsgo/internal/rust`
- `python3 scripts/test-go-no-sqlite.py`
- `git diff --check`
