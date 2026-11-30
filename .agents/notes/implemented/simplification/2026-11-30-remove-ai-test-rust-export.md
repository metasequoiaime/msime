# Agent Note: 删除 AI 测试的 Rust 导出

Status: implemented

## Problem

`ai_test` 已由 Go 的 provider 服务提供，路由表默认在桌面和 Android 交给 Go。Host API 仍保留没有真实调用方的 `msime_client_ai_test` Rust C 导出、dispatch 行和重复 ABI 测试。

## Decision

删除 `msime_client_ai_test` 的 Rust 导出、C 头文件声明、Rust dispatch 行、重复 Rust 测试和导出清单记录。Go AI 测试处理器与既有 Go 路由测试继续保留，`ai_models` 和 endpoint 校验等仍在 Rust Host API 中使用的入口不变。

## Alternatives considered

- 保留导出作为旧设置宿主兼容入口。导出清单没有真实进程调用方，且 Go 已是默认 owner，因此不采用。
- 一起删除 Rust 的全部 AI 设置辅助函数。`ai_models` 和 endpoint 校验仍由其他 Host API 入口使用，超出本次无调用方导出清理，因此不采用。

## Consequences

Host API 不再声明或导出 AI 测试 C 函数，旧 Rust fallback 不能通过 dispatch 回退。Go AI 测试的请求校验、网络错误和响应投影继续由 Go 测试覆盖。
