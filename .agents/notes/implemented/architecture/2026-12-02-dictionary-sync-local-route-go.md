# Agent Note: 将 dictionary_sync 的本地改词路径切到 Go

Status: implemented

## Problem

即使同步状态已经存在，`dictionary_sync` 的 `local_change` 仍直接回退 Rust，Go capture/apply 规则没有进入实际宿主路由。

## Decision

对已配置、已有状态且注入个人词库 Engine 的 `local_change` 请求，服务层读取 Go 状态、执行 `RunLocal`、通过私有原子 sink 写回，并返回 Go 的 report/status。网络触发和没有可用状态的请求继续留给后续完整 run 接线。

## Alternatives considered

- **现在替换所有 run 触发器。** 网络、密钥环和 push 仍未接完，直接替换会改变同步语义，因此先切本地改词路径。

## Consequences

真实宿主的本地改词已经不再依赖 Rust fallback，outbox 和 applied 会立即持久化，后续网络 run 可以接着读取。
