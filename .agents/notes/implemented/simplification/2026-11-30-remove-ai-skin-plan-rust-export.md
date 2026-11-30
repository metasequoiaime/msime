# Agent Note: 删除 AI skin plan 的 Rust 导出

Status: implemented

## Problem

`ai_skin_plan` 已由 Go AI skin 服务和路由提供，Host API 的 `msime_client_ai_skin_plan` 没有真实调用方，却继续携带完整的 Rust 请求解析、提示词和图片校验实现。

## Decision

删除 Rust 的 AI skin plan 请求类型和 C 导出、dispatch 行、头文件声明、重复 ABI 测试和导出清单记录。AI skin generate、job、cancel 及 Go 的生成计划测试保持不变。

## Alternatives considered

- 保留导出供 HarmonyOS 或其他旧宿主调用。当前导出清单没有真实调用方，Go 已拥有同一计划边界，因此不采用。
- 一起删除 AI skin 的其它 Rust 导出。generate、job 和 cancel 仍属于未迁移的宿主流程，超出本次无调用方清理，因此不采用。

## Consequences

Host API 不再声明或编译 AI skin plan Rust 入口。Go 路由成为该方法的唯一业务 owner，旧 Rust fallback 不能通过 dispatch 回退。
