# Agent Note: 账号昵称展示计算迁到 Go

Status: implemented

## Problem

`account_name` 仍由 Rust host-api 调账号服务层计算昵称草稿、默认显示名和合法性。Go `core/account` 已经有相同的 `PresentName` 实现与测试，但 wire 入口仍在 Rust。

## Decision

`core/svc/account_name.go` 复用 `account.PresentName`，保留 16 KiB 请求上限、严格字段解码、UI 空白规范化、默认显示名和 64 字符/128 UTF-16 单元元数据。`account_name` 在 macOS、Linux、Windows 默认路由到 Go，并保留逐方法 Rust 回退。

## Alternatives considered

- **继续从 Rust host-api 调账号服务层**：会保留一个没有 I/O 的纯展示逻辑在 Rust，无法推进业务所有权迁移。
- **在 svc 中复制昵称规则**：会与 `core/account` 现有共享合同实现分叉，增加合法性漂移风险。

## Verification

- `core/account` 既有昵称实现测试继续通过。
- svc 测试覆盖规范化昵称 envelope。
- Router 入口测试覆盖默认 Go 路由和 Rust 回退。
- Go 1.27.3 下 account、svc、router 普通/race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面设置进程可由 Go 计算账号昵称展示状态，账号会话、网络和持久化仍待后续迁移。

## Existing notes audit

检索 `account_name`、`PresentName` 和昵称共享合同相关笔记，没有发现需要覆盖的旧决定或冲突提案。
