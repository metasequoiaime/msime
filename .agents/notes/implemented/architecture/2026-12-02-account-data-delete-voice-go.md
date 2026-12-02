# Agent Note: 宿主会话存储的数据删除语音分区迁到 Go

Status: implemented

## Problem

`session_store` 模式的 `account.data_delete` 已经由 Go 删除登录账号的数据分区，但请求包含 `voice` 时仍整体回退 Rust。这样宿主会话存储无法复用 Go 已有的匿名语音样本删除逻辑，Rust 继续持有这一条可独立迁移的编排路径。

## Decision

Go 先用登录会话令牌删除请求中的全部分区。登录账号删除成功后，如果包含 `voice`，Go 通过同一宿主存储创建匿名会话，并以 `StoreAnonymousIdentity` 读取匿名身份，调用 `DeleteAnonymousVoiceSamples`。匿名删除失败只写入 `voice_samples` 结果，不撤销已完成的登录账号删除。请求不含 `voice` 时继续返回空值，网络、会话存储、登录令牌和错误映射沿用已有 Go 路径。Rust 保留未迁移的账号操作和显式回退。

## Alternatives considered

继续把含 `voice` 的请求交给 Rust 可以避免接入匿名宿主存储，但会使相同的登录账号删除逻辑按分区选择两套实现。直接删除匿名会话文件会绕过身份重新登录、刷新和存储锁，因此采用已有的匿名样本删除方法。

## Consequences

宿主会话存储的数据删除由 Go 统一处理登录账号分区和匿名语音样本清理。登录账号删除成功后匿名清理失败的结果保持可重试语义，响应仍为成功并携带 `voice_samples`。Rust 不再承载包含 `voice` 的这条数据删除路径。

## Verification

新增合成宿主会话存储和 HTTPS 测试，确认先用登录令牌删除登录账号分区，再用匿名令牌删除语音分区，返回 `voice_samples.ok`，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
