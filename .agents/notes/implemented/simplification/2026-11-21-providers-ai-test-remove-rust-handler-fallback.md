# Agent Note: 移除 provider AI 测试 handler 的 Rust 回退

Status: implemented

## Problem

`providers.ai_test` 与普通 `ai_test` 共用 Go 的 AI 请求和响应实现，但 Go handler 在 `Deps.Network` 未注入时仍主动调用 Rust。这样默认 Go 路由的依赖缺失会绕过自己的错误契约。

普通 `ai_test` 的同类收窄记录在 [移除 AI 测试入口的 Rust handler 回退](./2026-11-21-ai-test-remove-rust-handler-fallback.md)。

## Decision

`providers.ai_test` 在 Go handler 内不再调用 Rust。未注入 `Deps.Network` 时直接返回 `ai_test_unavailable`，服务商 Token 过滤、端点校验、网络请求和响应解析保持现有 Go 行为。Rust 仍可通过 `MSIME_CORE_ROUTE=providers.ai_test=rust` 选择整方法回滚。

## Alternatives considered

继续把依赖缺失交给 Rust 可以兼容实验宿主，但会让两个已经统一的 Go AI 测试入口在同一错误场景下走不同实现，并掩盖启动配置错误。删除整方法 Rust 路由会破坏故障恢复能力，因此只移除 handler 内部回退。

## Consequences

桌面默认 Go 路由在网络依赖缺失时稳定返回 `ai_test_unavailable`，不会把 provider 请求转交 Rust。直接注册 Go handler 的测试宿主需要注入 `Deps.Network` 执行真实请求，整方法显式 Rust 回滚仍保留。

验证新增无网络依赖且 Rust caller 不应执行的回归测试，并继续运行 AI 服务和路由测试。
