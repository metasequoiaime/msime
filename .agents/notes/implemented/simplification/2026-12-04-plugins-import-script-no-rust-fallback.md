# Agent Note: 插件脚本导入移除 Rust 回退

Status: implemented

## Problem

插件导入的脚本页请求已经由 Go 负责源文件快照、包校验和安装事务，但没有 `ScriptModuleValidator` 时仍回退到 Rust 的本地归档验证。这样导入 owner 会切换，也会绕过 Go 对依赖缺失的明确错误。

## Decision

脚本页缺少模块校验器时直接返回 `engine_unavailable`。非脚本导入、校验器可用时的脚本导入和显式回退入口保持不变。

## Alternatives considered

- **继续调用 Rust 本地导入。** 会让已由 Go 持有的源快照和安装事务跨语言重放，因此没有采用。
- **跳过脚本模块校验。** 会把未经 Engine 验证的 Wasm 写入插件目录，破坏脚本安全边界，因此没有采用。

## Consequences

脚本导入未接线校验器时稳定返回 `engine_unavailable`，不会调用 Rust。校验器接入后沿用 Go 导入路径。

## Verification

新增测试覆盖脚本页缺少校验器的导入请求，断言返回 `engine_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
