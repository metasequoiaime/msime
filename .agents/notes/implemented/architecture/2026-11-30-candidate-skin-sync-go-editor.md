# Agent Note: 候选皮肤整库同步优先使用 Go 草稿编辑器

Status: implemented

## Problem

候选皮肤整库同步已经由 Go 负责远端对账和状态记录，但每个本地草稿的检查与下载安装仍无条件调用 `candidate_skin_editor` 的 Rust 入口。这样支持的图片格式仍经过 Rust，Go 编辑器的校验和安装逻辑没有覆盖整库同步路径。

## Decision

整库同步的 `check` 和 `create` 先直接调用 Go `skin/editor.Draft`。Go 能处理的图片格式不再经过 Rust。若 Go 明确返回 `editor.ErrNeedsNative`，只把当前草稿交给已有的 `candidate_skin_editor` Rust 回退，保持 JPEG 等尚未支持格式的兼容行为。其它错误直接沿用 Go 编辑器的错误，整库同步继续按当前包记录跳过或失败。

安装仍使用 Go 编辑器的原子目录安装和写锁，替换语义保持为同步下载的强制替换。Rust 回退只接收完整的当前草稿，不重新执行整轮同步。

## Alternatives considered

- **整轮同步继续交给 Rust。** 会让支持格式继续走 Rust，并在部分副作用完成后重新执行整轮网络和文件操作，因此不采用。
- **删除 JPEG 回退。** Go 当前明确保留 `ErrNeedsNative`，删除回退会改变尚未支持图片格式的行为，因此不采用。

## Consequences

PNG、GIF、WebP 等 Go 编辑器支持的同步包不再调用 Rust。暂不支持的 JPEG 仍保持单包回退，整轮状态和远端对账仍由 Go 持有。

## Verification

`TestCandidateSyncDraftUsesGoForSupportedImages` 验证 Go 检查和安装都不调用 Rust。`go test ./core/svc ./core/skin/sync -count=1`、候选皮肤与社区范围的 `go test -race`、`go vet ./core/svc ./core/skin/sync` 和 `pnpm run verify-notes` 已通过。
