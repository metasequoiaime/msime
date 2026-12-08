# Agent Note: 云同步设置三方合并接入 Go

Status: implemented

## Problem

云同步设置三方合并仍只有 Rust policy 实现。后续 Go `run` 编排若自行处理基线摘要和本机覆盖规则，容易在首次合并、云端独有键和本机未改键上产生分叉。

## Decision

Go `core/cloudsync` policy 增加设置值摘要、逐键基线摘要和三方合并。以云端文档为底，本机值只有在没有基线或摘要不同于基线时覆盖同名键，本机独有键保留，云端独有键保留。

## Alternatives considered

- 继续在 Rust 驱动里保留设置合并。这样 Go 后续 run 只能通过完整 Rust ABI 获取合并结果，无法独立接管设置分类。
- 直接把本机整份设置覆盖到云端。规则简单，但会覆盖另一设备在本机未修改的键，偏离已确定的三方合并语义。

## Consequences

Go 已能生成与 Rust 规则一致的标量摘要和设置合并结果，纯逻辑不涉及网络、状态文件或宿主写回。`run/commit` 的完整网络和提交 owner 仍由 Rust 持有。

## Verification

- `go test ./core/cloudsync -count=1`
- `go test ./core/svc -count=1`
- `go vet ./core/cloudsync ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
