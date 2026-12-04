# Agent Note: 插件脚本目录移除 Rust 回退

Status: implemented

## Problem

`plugins` 的脚本目录页已经由 Go 负责目录扫描和响应封装，但缺少 `ScriptModuleValidator` 时 `pluginsCatalogGo` 会报告未处理，顶层随后把请求交给 Rust。这样脚本目录读取会绕过 Go 的 Engine 依赖边界。

## Decision

脚本页缺少模块校验器时直接返回 `engine_unavailable`。非脚本目录扫描、校验器可用时的脚本目录以及显式路由回退保持不变。

## Alternatives considered

- **继续回退 Rust。** 会让同一脚本目录请求在 Go 和 Rust 两套扫描器之间切换，因此没有采用。
- **忽略脚本校验继续返回目录。** 会展示未经 Engine 验证的脚本模块状态，不能证明目录内容安全，因此没有采用。

## Consequences

脚本目录页未接线校验器时稳定返回 `engine_unavailable`，不会调用 Rust。校验器接入后沿用 Go 扫描器。

## Verification

新增测试覆盖脚本页缺少校验器的请求，断言返回 `engine_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
