# Agent Note: provider 凭据测试移除 Rust 回退

Status: implemented

## Problem

provider 凭据测试的豆包 WebSocket 分支尚未由 Go 实现，但三个 Go 凭据测试入口会把这类请求隐式交给 Rust。这样相同入口会随 provider 类型切换 owner，且 Go 无法明确报告该协议能力缺失。

## Decision

豆包 WebSocket 凭据测试直接返回 `credential_test_unavailable`，删除该入口的 Rust 转发 helper。HTTP 凭据测试和其它 provider 的 Go 路径保持不变。

## Alternatives considered

- **继续回退 Rust。** 会掩盖 Go 当前没有 WebSocket 测试实现的事实，因此没有采用。
- **伪造 HTTP 探测。** WebSocket 鉴权帧和协议不同，伪造 HTTP 成功会给出错误测试结果，因此没有采用。

## Consequences

豆包 WebSocket 凭据测试不会调用 Rust，返回稳定的 `credential_test_unavailable`。接入 Go WebSocket 协议后可替换该明确错误边界。

## Verification

新增测试覆盖 `voice.asr`/`doubao`，断言返回 `credential_test_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
