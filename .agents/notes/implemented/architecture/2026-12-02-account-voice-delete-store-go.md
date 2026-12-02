# Agent Note: 宿主会话存储的匿名语音删除迁到 Go

Status: implemented

## Problem

`session_store` 模式的 `account.voice_delete` 仍由 Rust 处理，目录模式已经由 Go 支持匿名语音样本删除、最近登录失败后的匿名重登录和无身份幂等成功。移动宿主的删除重试因此仍使用另一套匿名会话逻辑。

## Decision

Go 通过 `HostSessionStorage` 创建匿名会话，使用 `StoreAnonymousIdentity` 读取匿名身份，并复用 `Session.DeleteAnonymousVoiceSamples` 删除 `voice` 分区。没有匿名身份和会话时直接成功，不创建匿名账号。已有匿名会话过期时按既有规则用保存的身份重登录并写回匿名会话。实名会话不参与操作，其他账号操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让宿主存储请求走 Rust 会保留目录和移动两套匿名删除与重登录实现。复用实名会话令牌会删除错误账号的数据，自动注册匿名身份则会给本地无样本状态增加联网副作用，因此都不采用。

## Consequences

目录和宿主会话存储的匿名语音删除共享 Go 的身份一致性、刷新和详细错误语义。移动宿主可以在删除账号或云端数据后单独重试匿名样本清理。

## Verification

新增合成宿主会话存储和 HTTPS 测试，确认 Go 使用匿名令牌删除语音、遇到 `account_recent_login_required` 后重登录并二次删除，且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
