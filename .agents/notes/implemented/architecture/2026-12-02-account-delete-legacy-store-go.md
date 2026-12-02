# Agent Note: 宿主会话存储的旧账号注销迁到 Go

Status: implemented

## Problem

`session_store` 模式的旧 `account.delete` 操作仍由 Rust 处理，目录模式已经由 Go 完成普通错误映射的账号删除、本地实名会话清理和匿名语音样本清理。移动宿主的同一公开操作因此继续跨越两套会话生命周期实现。

## Decision

Go 复用宿主会话存储创建的 `Session.DeleteAccount`，保持旧 `delete` 的普通账号错误映射。远端删除成功后清理实名会话，再通过匿名宿主会话清理语音样本，结果放在 `voice_samples` 中。匿名清理失败不撤销已完成的账号删除，删除失败时不执行匿名清理。详细 `account_delete` 的重试错误合同由独立路径负责。

## Alternatives considered

继续让旧 `delete` 走 Rust 可以保持改动最小，但会让移动宿主和目录宿主的删除生命周期分裂。复制删除与匿名清理代码会绕过 Go 会话的刷新锁和代次检查，因此复用已验证的详细会话实现并仅选择普通错误入口。

## Consequences

移动宿主的旧账号注销与目录模式共享远端删除、实名会话清理和匿名语音结果语义。旧操作仍返回普通错误码，详细操作继续返回详细失败码和重试秒数。

## Verification

新增合成宿主会话存储和 HTTPS 测试，确认旧 `delete` 通过 Go 删除账号并清理实名会话，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
