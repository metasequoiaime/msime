# Agent Note: 匿名语音删除无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `voice_delete` 已经由 Go 管理匿名身份和远端删除，但网络服务未注入时入口仍把请求交给 Rust。没有匿名身份时这一步本来不需要联网，却仍然依赖 Rust 才能返回成功。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `voice_delete` 先由 Go 校验空 action。若本地没有匿名身份，直接返回成功且不联网；若存在匿名身份，返回 `account_unavailable` 并等待网络服务恢复。移动会话和旧目录路径继续保留 Rust，网络可用时的匿名令牌刷新和远端删除不变。

## Alternatives considered

无网络时所有请求都返回不可用可以避免读取身份文件，但会让“没有样本可删”的已有成功契约依赖网络。无网络时删除本地身份或会话会伪造云端删除成功，因此没有采用。

## Consequences

没有匿名语音身份的桌面目录可以在无网络时完成幂等清理，有身份但无法访问云端时得到明确不可用错误。网络可用时的语音样本删除行为保持原状。

## Verification

服务测试覆盖无网络无身份成功、存在身份返回 `account_unavailable`，并确认两种情况都不调用 Rust。现有 HTTPS 测试继续覆盖匿名令牌刷新、旧目录接管和远端二次删除。
