# Agent Note: 账号 QQ 群助手绑定迁到 Go

Status: implemented

## Problem

`account` 的 QQ 群助手绑定列表、绑定码兑换和解绑操作只有 Rust 账号客户端实现。Go 账号路由已经承载目录会话的其他账号操作，但这三个操作仍在同一入口回退 Rust，导致桌面账号页不能完全由 Go 账号客户端处理。

## Decision

Go 增加 QQ 绑定协议的窄账号客户端。列表读取 `GET /v1/users/me/qq-links`，兑换使用 `POST`，解绑使用带数字编号的 `DELETE`。本地校验沿用 Rust 的边界，绑定码先删除空白和连字符再检查八位 ASCII 数字，绑定编号限制为不以零开头的最多 19 位数字，列表最多保留 10 条合法 RFC 3339 记录并跳过坏行。带 `legacy_directory` 的目录请求先通过 `AdoptLegacyAccountSession` 接管旧会话，再复用同一 Go 路径。账号服务层只在目录会话且网络服务可用时接管，注入会话和无网络请求继续走 Rust。

## Alternatives considered

仅把列表读取迁到 Go、把兑换和解绑留给 Rust，会让同一页的错误映射和实名会话刷新分裂。把服务端返回的绑定行原样交给界面可以减少解析代码，但会失去 Rust 已有的坏行过滤和编号约束。复用 Go 账号会话的认证刷新，并在客户端层保留同样的本地形状校验，因此采用这一方案。

## Consequences

目录账号会话的 QQ 绑定页以及旧目录会话路径不再依赖 Rust，服务端的 `account_qq_link_code_not_found`、`account_qq_link_limit` 等错误仍由账号客户端原样映射。移动注入存储和无网络路径的 Rust 所有权保持不变。

## Verification

svc 测试覆盖非法动作、未登录、无网络回退和旧目录接管后的 Go 列表请求。旧目录测试使用合成会话与本地 HTTPS 服务，确认目标文件迁移且 Rust 未被调用。
