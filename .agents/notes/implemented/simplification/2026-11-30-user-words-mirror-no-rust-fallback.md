# Agent Note: 用户词条镜像的请求边界不再回退 Rust

Status: implemented

## Problem

`user_words_mirror` 的完整合并、持久化和 Engine 适配已经在 Go `core/userwords` 中实现，但请求 JSON、必填字段或路径方案解析失败时仍把请求交给 Rust。这样 Go 路由对同一方法的错误边界不稳定，也让无效请求继续触发 Rust dispatcher。

## Decision

Go 直接返回 `invalid_user_words_mirror`，覆盖空请求、缺少操作或目录、以及无效 `options`。业务实现和没有个人词库 Engine 时的 `engine_unavailable` 行为保持不变，合法请求不改变镜像文件格式、合并规则或 Engine 写入顺序。

## Alternatives considered

- **继续把无效请求交给 Rust**：可以保持旧 dispatcher 的错误细节，但 Go 与 Rust 的校验边界会继续分叉，且无效请求仍依赖 Rust 进程，因此不采用。
- **删除整个 Rust route**：没有个人词库 Engine 的宿主仍需要明确的 `engine_unavailable`，并且这超出本次只收口请求边界的范围，因此不采用。

## Consequences

无效 `user_words_mirror` 请求不会再调用 Rust，Go 路由成为这些请求的唯一校验者。合法镜像和 Engine 缺失时的结果保持原状。
