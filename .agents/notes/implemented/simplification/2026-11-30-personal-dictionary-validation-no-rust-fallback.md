# Agent Note: 个人词库 Go 请求边界不再回退 Rust

Status: implemented

## Problem

`personal_dictionary_request` 的列表、编辑和重置实现已经在 Go 中拥有 Engine 适配，但请求 JSON、路径选项和 Go 已拥有的列表/编辑参数校验失败时仍回退 Rust。无效请求因此绕过 Go 的统一错误边界。

## Decision

Go 直接返回 `invalid dictionary buffer`，覆盖请求解码、缺少 action、缺少必需路径选项、列表分页边界和编辑 action 形状错误。保留未知操作的 Rust fallback，因为该操作集合仍有未迁移能力。保留 Engine 缺失、Engine 错误、维护租约和集合重置行为。

## Alternatives considered

- **保留所有请求错误的 Rust fallback**：可以继续支持旧操作，但会让 Go 已拥有的操作依赖 Rust 的错误形状和边界，因此不采用。
- **把未知操作也直接判为 Go 错误**：会提前关闭尚未迁移的旧 personal dictionary 能力，因此不采用。

## Consequences

Go 拥有的个人词库请求在无效输入时不会调用 Rust，未知操作仍可由旧实现回答。合法列表、编辑、重置和同步行为保持不变。
