# Agent Note: 宿主会话存储的详细账号注销迁到 Go

Status: implemented

## Problem

`session_store` 模式的 `account_delete` 仍由 Rust 处理，目录模式已经由 Go 完成详细账号删除、本地实名会话清理和匿名语音样本清理。移动宿主无法复用同一套账号代次、匿名身份和失败结果语义。

## Decision

Go 通过 `HostSessionStorage` 和 `session_store` wire 原语创建实名与匿名会话，使用 `Session.DeleteAccountDetailed` 删除远端账号并清理实名会话。删除成功后，Go 使用同一宿主存储中的匿名身份和匿名会话调用 `DeleteAnonymousVoiceSamples`，结果放在 `voice_samples` 中，匿名清理失败不撤销已经完成的账号删除。删除失败时保留实名会话并直接返回详细账号错误。其他账号操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让移动注销走 Rust 可以避免接入宿主匿名身份存储，但会保留目录和移动两套不可逆操作语义。只删除实名会话文件会绕过远端删除、代次检查和匿名样本清理，因此采用现有详细会话方法。

## Consequences

目录和宿主会话存储的详细注销共用 Go 的远端删除、实名会话清理和匿名语音结果合同。移动宿主不再因 `account_delete` 切换到 Rust，注销失败时本地会话仍可重试。

## Verification

新增合成宿主会话存储和 HTTPS 测试，确认 Go 先删除登录账号、再删除匿名语音样本，返回 `voice_samples.ok`，清理实名会话，并且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
