# Agent Note: 收口社区动作形状的 Rust 回退

Status: implemented

## Problem

社区入口在 `action` 缺失、为 `null` 或不是对象时，把整个请求交给 Rust。此时没有可识别的社区操作，Rust 回退只是在绕过 Go 的请求形状边界。

## Decision

社区入口无法把请求解析成动作探针时直接返回 `community_invalid`。有效动作、缺失操作名以及真实脚本或皮肤 native 能力缺口仍分别按现有路径处理。

## Alternatives considered

继续回退 Rust会保留旧入口对 malformed JSON 形状的处理，但会让无效请求绕过 Go。把所有社区未知操作都改为 Go 错误会改变潜在兼容动作，因此只处理动作形状错误。

## Consequences

动作形状错误不再调用 Rust，返回稳定的 `community_invalid`。有效社区请求和 native fallback 语义保持不变。

## Verification

新增测试覆盖缺失、`null` 和数组动作，断言返回 `community_invalid` 且 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc`、笔记门禁和差异检查。
