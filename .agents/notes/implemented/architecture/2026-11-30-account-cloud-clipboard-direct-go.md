# Agent Note: 账号云剪贴板直接动作绕过 Engine 回退

Status: implemented

## Problem

账号云剪贴板的 Go 入口已经拥有账号客户端的直接 HTTP 方法，但入口在所有动作前都要求注入 `E2ECodec`。删除、开关、置顶、保留期和清空不经过端到端驱动，缺少 Engine 时仍被错误地报告为 Engine 不可用，无法使用已经具备的 Go 账号路径。

## Decision

Go 将 `delete`、`set_enabled`、`pin`、`set_retention` 和 `clear` 识别为直接账号动作。目录会话、网络服务和账号凭据边界保持不变，这些动作使用没有 Engine 的普通 `account.Session`，调用现有的账号客户端 HTTP 方法。列表、添加、设备管理和重置继续要求 `E2ECodec`，缺少时返回 `engine_unavailable`，不调用 Rust。目录会话缺少网络服务时由 Go 返回 `account_unavailable`，边界见[账号云剪贴板无网络边界迁到 Go](./2026-12-01-account-cloud-clipboard-no-network.md)。

本片细化了[账号云剪贴板移除桌面 E2E Rust 回退](2026-11-21-account-cloud-clipboard-e2e-fallback-removal.md)的 Engine 边界。原笔记中“目录请求缺少 Engine 直接报错”的规则现在只适用于真正经端到端驱动的动作，移动 `session_store`、旧目录和 WebDAV 来源仍不进入这条 Go 路径。

## Alternatives considered

- **所有动作继续要求 Engine** — 实现最简单，但会让不经过端到端驱动的账号 HTTP 操作依赖无关的 Engine 注入，扩大旧回退边界，因此没有采用。
- **在 Go 中复制端到端密钥串协议** — 能覆盖更多动作，但会重复 Engine 持有的密钥串格式、冲突和设备登记状态，因此保留现有 Engine 边界。

## Consequences

- **收益**：直接账号动作在缺少 Engine 时仍可由 Go 复用账号客户端执行，E2E 动作的缺失依赖继续以明确错误暴露。
- **代价与已知上限**：端到端动作和移动宿主存储仍依赖 Rust/Engine。直接动作的网络认证和账号状态仍由 `account.Session` 负责。

## Verification

`go test ./core/svc -run 'AccountCloudClipboard|CloudClipboardE2E' -count=1` 覆盖直接动作无 Engine、E2E 动作缺少 Engine 和不调用 Rust 的边界。
