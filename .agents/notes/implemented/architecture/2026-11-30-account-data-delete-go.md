# Agent Note: 云端数据删除接入 Go

Status: implemented

## Problem

目录模式的 `data_delete` 仍由 Rust 处理。Go 账号客户端已经能够发送详细的分区删除请求，匿名语音样本清理也已用于账号注销和独立语音删除，但删除云端数据的主账号请求与 `voice_samples` 组合仍没有进入 Go。

## Decision

目录模式、没有 `session_store` 的 `data_delete` 由 Go 接管。请求严格校验非空、不重复且属于 `preferences`、`dictionary`、`phrases`、`clipboard`、`voice` 的分区，登录账号只用自己的会话调用 `DELETE /v1/users/me/data`。主账号删除失败时直接返回详细账号错误，不触碰匿名会话。

请求包含 `voice` 且主账号删除成功时，再用同一目录的匿名会话清理匿名账号语音样本，结果放进 `voice_samples`。不含 `voice` 时返回 `null`，不读取或创建匿名会话。匿名清理失败不撤销主账号分区删除，失败结果保留详细错误和 `retry_after_seconds`。旧目录会话接管沿用账号入口的无覆盖规则，移动 `session_store` 和显式 Rust 回退保持原边界。

## Alternatives considered

- **继续让整个 `data_delete` 走 Rust。** 能暂时避免组合返回值，但会让已迁移的账号客户端和匿名清理逻辑在最重要的破坏性操作上继续分叉。
- **把登录账号和匿名账号分区删除合并成一次请求。** 两个账号的令牌与数据归属不同，服务端只接受当前令牌所属账号，无法保证删除语义。
- **不含 `voice` 也创建匿名会话。** 这会增加本地文件访问和联网副作用，且与分区选择无关，因此保持匿名路径完全不可达。

## Consequences

目录宿主可以在 Go 中删除登录账号选定的云端分区，并按 `voice` 选择返回匿名语音样本的独立结果。主账号失败时不会消耗匿名登录额度，匿名失败时宿主可以只重试 `voice_delete`。移动宿主、旧目录以外的存储和未迁移的其他数据操作继续由 Rust 处理。

验证覆盖含 `voice` 的主账号与匿名分区顺序、不含 `voice` 时不访问匿名会话、请求体分区校验以及 Rust caller 未被调用。
