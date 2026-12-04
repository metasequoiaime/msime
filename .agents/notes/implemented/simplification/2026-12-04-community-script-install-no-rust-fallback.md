# Agent Note: 社区脚本安装移除 Rust 回退

Status: implemented

## Problem

社区 `plugin_install` 已由 Go 负责请求校验、账号网络和插件安装事务，但脚本插件缺少 `ScriptModuleValidator` 时仍把请求交给 Rust。这个依赖缺失会绕过 Go 的安装边界，也让脚本包在两个 owner 之间切换。

## Decision

脚本插件安装缺少模块校验器时直接返回 `engine_unavailable`。非脚本插件、校验器可用时的 Go 安装以及真实 native 能力缺口保持原有边界。

## Alternatives considered

- **继续回退 Rust。** 会让已由 Go 持有的社区安装事务重新跨语言执行，因此没有采用。
- **跳过脚本模块校验。** 会把未经 Engine 验证的 Wasm 包写入插件目录，破坏安装安全边界，因此没有采用。

## Consequences

脚本校验器未接线时，社区脚本安装稳定返回 `engine_unavailable`，不会调用 Rust。校验器接入后沿用现有 Go 安装流程。

## Verification

更新测试覆盖缺少校验器的脚本安装请求，断言返回 `engine_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
