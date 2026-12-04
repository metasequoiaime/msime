# Agent Note: 候选皮肤同步移除 Rust 回退

Status: implemented

## Problem

候选皮肤同步器已经由 Go 负责云端对账和本地安装，但仍通过 `NativeDrafts` 在图片解码缺失时调用 `candidate_skin_editor` Rust 入口。这样同步事务会在 Go 与 Rust 两个 owner 之间切换。

## Decision

移除同步器的 `NativeDrafts` 回调和 Rust 草稿转发。Go 编辑器遇到严格解码能力缺失时记录 `engine_unavailable`，其它同步状态、上传、下载和删除事务保持不变。

## Alternatives considered

- **保留同步专用 Rust 回调。** 会让编辑器入口虽然已去回退，同步入口仍重放旧事务，因此没有采用。
- **把不支持图片记成普通无效图片。** 会丢失 Engine 依赖缺失信息，因此没有采用。

## Consequences

候选皮肤同步不再调用 Rust 编辑器。严格解码器缺失的包会被明确记录为 `engine_unavailable`，支持的图片继续由 Go 完成同步。

## Verification

更新同步器和 Go 编辑器测试，运行 `go test ./core/svc ./core/skin/sync -run 'TestCandidateSync|TestReconcile' -count=1`、`go vet ./core/svc ./core/skin/sync`、`pnpm run verify-notes` 和 `git diff --check`。
