# Agent Note: 收口社区缺失动作的 Rust 回退

Status: implemented

## Problem

社区入口对缺少 `action.operation` 的请求会把动作当作未知远程操作并回退 Rust。空动作没有兼容业务，继续回退会绕过 Go 的统一社区错误边界。

## Decision

社区请求在解析出动作后先要求 `operation` 非空。缺失动作直接返回 `community_invalid`，已知远程和本地动作以及脚本、皮肤 native 回退保持不变。

## Alternatives considered

继续回退 Rust 可以保留旧入口对空动作的处理，但会把无效请求交给未迁移 owner。把所有未知操作都改为 Go 错误会影响可能仍由 Rust 支持的兼容动作，因此只收口空动作。

## Consequences

缺失动作的社区请求不再调用 Rust，错误码稳定为 `community_invalid`。有效动作和真实 native 能力缺口不受影响。

## Verification

新增测试断言缺失 `operation` 返回 `community_invalid` 且 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc`、笔记门禁和差异检查。
