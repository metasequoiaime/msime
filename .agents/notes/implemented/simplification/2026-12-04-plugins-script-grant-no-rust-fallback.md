# Agent Note: 插件脚本授权移除 Rust 回退

Status: implemented

## Problem

`plugins.set_script_grant` 已由 Go 负责动作校验、授权文件锁和写入，但缺少 `ScriptModuleValidator` 时仍把请求交给 Rust。这个依赖缺失会让同一授权事务在两个 owner 之间切换，也掩盖 Go Engine 接线错误。

## Decision

缺少脚本模块校验器时直接返回 `engine_unavailable`。已有校验器的 Go 授权事务和显式路由回退保持不变。

## Alternatives considered

- **继续回退 Rust。** 会让 Rust 重复执行已经迁移到 Go 的授权写入事务，因此没有采用。
- **跳过模块校验直接写授权。** 会允许未经校验的脚本声明进入授权文件，破坏安全边界，因此没有采用。

## Consequences

脚本模块校验器未接线时，授权请求稳定返回 `engine_unavailable`，不会调用 Rust。校验器接入后继续使用现有 Go 事务。

## Verification

新增测试覆盖缺少校验器的授权请求，断言返回 `engine_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
