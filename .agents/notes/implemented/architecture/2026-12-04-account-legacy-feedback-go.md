# Agent Note: 账号旧目录反馈接入 Go

Status: implemented

## Problem

目录模式的 `feedback` 已经由 Go 负责字段校验、会话认证和反馈上传，但请求同时带 `legacy_directory` 时，账号入口把它视为未迁移的旧目录操作，最终回退 Rust。这样旧版本目录中的登录会话不能复用现有 Go 反馈路径，且无网络时也无法在 Go 侧区分合法请求和非法请求。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `feedback` 时，入口先用现有 `accountPreparedFeedback` 校验反馈，再通过 `account.AdoptLegacyAccountSession` 按目标会话文件不存在才移动的规则接管旧目录会话，最后复用 `accountFeedbackCall` 发起反馈上传。网络不可用时，合法请求返回 `account_unavailable`，非法请求返回 `account_invalid`，两种结果都不调用 Rust。目标目录已有会话时，旧目录不会覆盖它。

旧目录的其他账号操作、移动端 `session_store`、仍需原生能力的操作和显式 Rust 路由继续保持原有边界。

## Alternatives considered

- **继续让带旧目录的反馈回退 Rust。** 能保持旧分派条件，但会让已有 Go 的反馈校验、共享会话读取和上传事务无法覆盖旧版本目录。
- **复制一套旧目录反馈上传实现。** 会重复网络、字段过滤和会话认证逻辑，且容易与无旧目录路径产生协议差异，因此复用统一的 `accountFeedbackCall`。
- **无网络时直接返回不可用而跳过校验和会话接管。** 会使非法请求的错误边界依赖 Rust，也无法保持旧目录接管与网络可用路径一致，因此先执行 Go 校验并按规则接管会话。

## Consequences

账号反馈可以从旧目录接管登录会话并由 Go 完成上传，旧目录会话不会覆盖新目录已有会话。无网络环境的反馈请求不再触发 Rust 业务回退。

代价是旧目录反馈仍依赖注入的网络服务完成远端上传，网络服务缺失时只提供校验后的不可用结果。移动端注入存储和其他尚未迁移的旧目录账号操作仍由现有路径处理。

## Verification

服务测试使用合成会话和本地 TLS 假服务，覆盖旧目录会话接管、反馈请求使用接管后的 Bearer token、Rust caller 未调用、目标目录已有会话时不覆盖，以及无网络时合法和非法反馈请求的 Go 错误边界。
