# Agent Note: 云同步常用语三方合并接入 Go

Status: implemented

## Problem

云同步常用语仍只有 Rust policy 实现。后续 Go `run` 若自行按 id 合并，会把同一正文在两台设备上重复出来，并错误地把本机暂存但未收下的正文当成删除。

## Decision

Go policy 按正文而不是 id 做常用语三方合并。云端已有正文沿用云端 id 和元数据，本机新增正文保留本机 id，云端独有且不在基线中的正文保留，本机和云端都删除的基线正文不复活。`unheld` 正文加入本机侧判断。同步写回计划按正文产生新增文本和本机 id 删除列表。

## Alternatives considered

- 按 id 合并。实现简单，但本机和云端的 id 不通用，同一正文会重复。
- 直接取本机或云端整份列表。会复活已删除正文，或丢掉另一侧新增正文。

## Consequences

Go 已具备常用语正文摘要、三方合并和本机写回计划，后续网络 `run` 可复用同一规则。常用语网络请求、状态租约和宿主实际写入仍由 Rust owner 持有。

## Verification

- `go test ./core/cloudsync ./core/svc -count=1`
- `go vet ./core/cloudsync ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
