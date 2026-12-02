# Agent Note: 宿主会话存储的数据摘要合并匿名语音迁到 Go

Status: implemented

## Problem

`session_store` 模式的 `account.data_summary` 已经由 Go 读取登录账号摘要，但始终返回 `anonymous_voice: unknown`。宿主会话存储同时保存匿名会话和身份，Rust 仍持有匿名语音摘要请求与合并逻辑。

## Decision

Go 先读取登录账号摘要。匿名会话存在时再请求匿名账号摘要，并将其 `voice` 分区合并到总字节数和分区列表，标记 `anonymous_voice: included`。匿名会话不存在时读取宿主存储中的匿名身份。身份和会话都不存在时标记 `none`，身份仍在、匿名摘要读取失败或存储读取异常时保留 `unknown`。汇总只读，不为过期匿名会话重新登录。宿主 `session_store` 原语和未迁移的账号操作继续保留 Rust owner。

## Alternatives considered

继续返回 `unknown` 可以避免第二次网络请求，但会丢失移动宿主已有的匿名语音计数能力。为了显示数量而重新登录匿名账号会消耗匿名登录额度，也改变只读摘要的失败语义，因此不采用。

## Consequences

移动宿主的数据摘要现在与目录模式共享匿名语音合并语义，响应可以区分 `included`、`none` 和 `unknown`。匿名请求失败只影响展示字段，不会让登录账号摘要失败。

## Verification

新增合成宿主会话存储和 HTTPS 测试，确认登录摘要和匿名语音摘要由 Go 读取并合并，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
