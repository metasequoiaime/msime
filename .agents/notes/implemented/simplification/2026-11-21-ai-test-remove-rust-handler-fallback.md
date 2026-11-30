# Agent Note: 移除 AI 测试入口的 Rust handler 回退

Status: implemented

## Problem

`ai_test` 的 Go handler 已负责请求校验、端点策略、网络请求、响应大小限制和回复解析。桌面宿主正常注入 `Deps.Network`，但网络依赖缺失时 handler 仍主动调用 Rust，使同一个 Go 路由在依赖配置错误时绕过自己的错误契约。

此前 `providers.ai_test` 与普通 `ai_test` 的 Go 网络实现已经统一，背景见[provider AI 测试入口迁到 Go](../architecture/2026-11-20-providers-ai-test-go-route.md)。

## Decision

`ai_test` 在 Go handler 内不再调用 Rust。未注入 `Deps.Network` 时直接返回 `ai_test_unavailable`，请求校验、网络错误和响应解析继续使用现有 Go 实现。Rust 仍可通过 `MSIME_CORE_ROUTE=ai_test=rust` 选择整方法回滚。

## Alternatives considered

继续在网络依赖缺失时调用 Rust 可以兼容忘记注入依赖的实验宿主，但会让 Go 默认路由的结果取决于另一套实现，并掩盖启动配置错误。删除整方法 Rust 路由会破坏故障恢复能力，因此只移除 handler 内部回退。

## Consequences

桌面默认 Go 路由在网络依赖缺失时稳定返回 `ai_test_unavailable`，不会把请求转交 Rust。直接注册 Go handler 的测试宿主需要注入 `Deps.Network` 才能执行真实请求，整方法显式 Rust 回滚仍保留。

验证新增无网络依赖且 Rust caller 不应执行的回归测试，并继续运行 AI 服务和路由测试。
