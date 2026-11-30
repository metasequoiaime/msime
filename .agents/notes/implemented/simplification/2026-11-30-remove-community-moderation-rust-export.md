# Agent Note: 删除 community moderation 的 Rust 导出

Status: implemented

## Problem

`community_moderation` 已由 Go 社区服务提供，路由表默认交给 Go。Host API 仍保留无真实调用方的 Rust C 导出、dispatch 行、独立 moderation 模块和重复 ABI 测试。

## Decision

删除 `msime_client_community_moderation` 的 Rust 导出、头文件声明、dispatch 行、moderation 模块和 Rust ABI 测试，重新生成 Host API 导出清单。Go 社区 moderation 处理器和其行为测试继续保留。

## Alternatives considered

- 保留导出作为移动宿主兼容入口。导出清单没有真实调用方，Go 已提供同一请求边界与错误投影，因此不采用。
- 只删除 dispatch 行而保留 C 导出。这样仍会暴露一条无调用方 Rust owner，无法完成清理，因此不采用。

## Consequences

Host API 不再声明或编译 moderation Rust 模块。Go 路由负责 reasons、report 和 error 三类操作，旧 Rust fallback 不能通过 dispatch 回退。
