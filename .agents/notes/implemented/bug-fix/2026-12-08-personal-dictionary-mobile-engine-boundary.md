# Agent Note: 保留移动个人词库队列 Engine 边界

Status: implemented

## Problem

个人词库 Go 路由在注入 `PersonalDictionaryEngine` 后，无条件接管 `list`、`edit` 和 `reset`。iOS 请求带 `preferences_directory` 时，这些动作还需要读取 `PersonalDictionaryStore` 的分页缓存、待处理请求、失败状态和集合重排，直接走桌面 Engine 会丢失移动队列语义。

## Decision

只有没有 `preferences_directory` 的桌面请求才使用 `PersonalDictionaryEngine` 的 `list`、`edit`、`reset` 窄路径。带共享偏好目录的移动请求继续调用 `PersonalDictionaryRequestEngine`。同步入口仍单独使用 `PersonalDictionaryEngine` 和 Go 队列。

## Alternatives considered

让移动请求也直接使用 Engine 可以减少一次原生调用，但会丢失个人词库队列页面和失败状态。把移动队列状态复制进 Engine 适配会扩大迁移范围，因此保留原边界。

## Consequences

桌面 Engine 路径继续由 Go 负责，iOS 设置页的队列列表、编辑和重置行为保持原有 Rust 语义。移动同步仍复用已经迁移的 Go 同步入口。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `git diff --check`
