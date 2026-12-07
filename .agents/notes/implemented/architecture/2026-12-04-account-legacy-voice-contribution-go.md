# Agent Note: 账号旧目录语音贡献无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `voice_contribution` 已由 Go 负责 Base64、WAV、文字和匿名贡献校验。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用这套校验，而是进入通用 Rust fallback。旧目录语音贡献因此与当前目录的无网络错误边界不一致。

## Decision

带目录会话、没有 `session_store`、操作为 `voice_contribution` 的请求统一进入 Go 路径。无网络时先调用现有 `accountPreparedVoiceContribution`，校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。音频、文本或字段非法时返回现有 Go 错误，不调用 Rust。网络可用时继续使用现有匿名会话和 multipart 上传路径。

## Alternatives considered

- **继续让旧目录无网络语音贡献回退 Rust。** 能保持原分派，但会让已经完成的 Go WAV 校验在旧目录场景失效。
- **无网络时直接返回不可用而跳过音频校验。** 会允许非法音频绕过本地边界，也让当前目录和旧目录的校验结果不同。
- **复制旧目录的音频解析和会话接管。** 会重复贡献准备逻辑，因此复用现有 Go 准备函数和会话迁移实现。

## Consequences

旧版本账号目录的语音贡献请求在无网络时也由 Go 给出稳定结果，合法请求会先迁移旧登录会话但不会发送网络请求。匿名语音贡献的网络令牌选择、WAV 时长和上传协议保持现状。

移动端注入存储和其他仍未迁移的账号操作继续保留原边界。

## Verification

服务测试使用合成 WAV、合成旧目录会话和 Rust recorder，覆盖合法请求返回 `account_unavailable`、会话移动、旧文件移除、坏音频返回 `account_invalid`，以及两种路径均未调用 Rust。
