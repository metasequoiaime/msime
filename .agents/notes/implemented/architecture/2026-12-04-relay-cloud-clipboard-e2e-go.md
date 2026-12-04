# Agent Note: HTTP 中继云剪贴板 E2E 迁到 Go

Status: implemented

## Problem

自建 HTTP 中继配置下，云剪贴板的列表、添加和设备操作仍从 Go 入口回退 Rust。Go 已有 E2E 驱动、密钥串持久化和中继 HTTP 传输，但只在 WebDAV 配置下复用了这套驱动，旧中继配置形成了重复 owner。

## Decision

HTTP 中继的 E2E 操作复用 WebDAV 路径已有的 `runRelayCloudClipboardE2EWithExchange`，把每个驱动请求交给现有 `sendRelayCloudClipboardExchange`。两种后端共用密钥串读取、锁、身份策略、驱动错误映射和请求状态恢复，HTTP 中继保留自己的 URL、Bearer token 和网络错误边界。

## Alternatives considered

- **继续让 HTTP 中继 E2E 走 Rust。** 这样会保留两套端到端驱动和密钥串生命周期，移动与桌面行为继续分叉，因此没有采用。
- **复制一套 HTTP 中继驱动循环。** 会重复密钥串切换、状态恢复和驱动错误映射，且容易与 WebDAV 路径产生差异，因此没有采用。

## Consequences

旧 HTTP 中继配置下的 `list`、`add`、设备审批和重置操作由 Go E2E 驱动处理，直连动作和 WebDAV 路径保持原有 Go 实现。缺少 E2E codec 或网络时明确返回对应错误，不再把业务请求转给 Rust。

## Verification

新增合成 HTTP 中继 E2E 测试，确认驱动请求通过 Go transport 完成且 Rust caller 未调用。运行 `go test ./core/account ./core/svc`、`go vet ./core/account ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
