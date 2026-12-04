# Agent Note: 候选皮肤编辑器移除 Rust 回退

Status: implemented

## Problem

候选皮肤编辑器的草稿校验和安装已经由 Go 负责，但严格图片解码器遇到暂不支持的编码时仍把请求交给 Rust。这样 Go 编辑器的 Engine 能力缺失会被旧实现掩盖，且相同草稿可能由两套事务处理。

## Decision

Go 编辑器遇到 `ErrNeedsNative` 时直接返回 `engine_unavailable`。Go 支持的 PNG、GIF、WebP 和 JPEG 路径不变，显式路由回退入口不影响本地错误边界。

## Alternatives considered

- **继续回退 Rust。** 会让 Go 已完成的草稿校验和安装事务跨语言重放，因此没有采用。
- **把不支持的图片当作普通无效图片。** 会丢失“需要 Engine 解码器”的依赖信息，错误无法区分，因此没有采用。

## Consequences

严格解码能力缺失时稳定返回 `engine_unavailable`，不会调用 Rust。解码器能力可用时继续沿用现有 Go 编辑器。

## Verification

新增测试覆盖 `ErrNeedsNative` 边界，断言返回 `engine_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
