# Agent Note: 移除 AI 模型列表的网络缺失回退

Status: implemented

## Problem

`ai_models` 和 `providers.ai_models` 的 Go handler 已负责端点规范化、网络请求、Bearer Token 和响应解析。网络依赖未注入时两个 handler 仍主动调用 Rust，使桌面默认 Go 路由绕过自己的错误契约。

两个入口的 Go 路由边界分别见[AI 模型列表迁到 Go](../architecture/2026-11-19-ai-models-go-route.md)和[provider AI 模型列表迁到 Go](../architecture/2026-11-19-providers-ai-models-go-route.md)。

## Decision

两个 Go handler 在 `Deps.Network` 未注入时直接返回 `ai_models_unavailable`，不再主动调用 Rust。端点校验、Token 过滤、网络限制和响应解析保持现有 Go 行为。`MSIME_CORE_ROUTE=ai_models=rust` 与 `MSIME_CORE_ROUTE=providers.ai_models=rust` 仍可分别选择整方法回滚。

## Alternatives considered

继续在网络依赖缺失时调用 Rust 可以兼容实验宿主，但会让两个已经统一的 Go 模型列表入口在同一错误场景下使用另一套实现，并掩盖启动配置错误。删除整方法 Rust 路由会破坏故障恢复能力，因此只移除 handler 内部回退。

## Consequences

桌面默认 Go 路由在网络依赖缺失时稳定返回 `ai_models_unavailable`，不会绕过 Go 模型列表实现。直接注册 Go handler 的测试宿主需要注入网络服务才能执行真实请求，两个整方法显式 Rust 回滚仍保留。

验证新增两个无网络依赖且 Rust caller 不应执行的回归测试，并继续运行 AI 服务和路由测试。
