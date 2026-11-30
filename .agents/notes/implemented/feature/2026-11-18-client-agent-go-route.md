# Agent Note: client_agent 拼装迁到 Go

Status: implemented

## Problem

`client_agent` 仍由 Rust host-api 调用账号服务层拼装宿主 User-Agent。Go `core/account` 已经有共享合同实现和测试，但 wire 入口仍在 Rust。

## Decision

`core/svc/account_agent.go` 复用 `account.ClientAgent` 和 `ValidClientAgent` 的共享规则，保留 16 KiB 请求上限、可选设备和系统字段、默认清洗值及 `account_invalid` 错误。`client_agent` 在 macOS、Linux、Windows 默认路由到 Go，并保留逐方法 Rust 回退。

## Alternatives considered

- **继续从 Rust host-api 调账号服务层**：共享 Go 合同已经存在，继续绕行会让设置进程的业务入口保留 Rust。
- **在 svc 里重新实现 User-Agent 清洗**：会复制 `core/account` 已有的跨语言合同逻辑，增加漂移风险。

## Verification

- `core/account` 既有 `shared/contracts/client-agent/cases.json` 测试继续通过。
- svc 测试覆盖合成宿主信息和 envelope。
- Router 入口测试覆盖默认 Go 路由和 Rust 回退。
- Go 1.27.3 下 account、svc、router 普通/race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面设置进程可由 Go 拼装 client agent，账号网络请求和会话持久化仍待后续迁移。

## Existing notes audit

检索 `client_agent`、`ClientAgent` 和 `client-agent/cases.json` 相关笔记，没有发现需要覆盖的旧决定或冲突提案。
