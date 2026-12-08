# Agent Note: 移除 iOS Go 设置宿主的云词库完整 Rust ABI

Status: implemented

## Problem

iOS Go 设置宿主已经由 Go 处理云词库账号请求、文本和文件快照以及快照队列，宿主专用恢复动作也固定返回 `snapshot_unavailable`。transport 仍注入 `CloudDictionaryEngine`，为完整 `msime_client_cloud_dictionary` 保留了没有生产调用者的 Rust 入口。

## Decision

iOS Go transport 不再实现或注入 `CloudDictionaryEngine`。云词库 Go 路由继续使用现有账号会话、文件快照和 `SnapshotProcessor` 路径。其他平台和 iOS 原生 App 的独立 Rust 调用不在本切片内。

## Alternatives considered

- 保留完整 ABI 作为备用。这样即使没有生产调用者，Go 设置宿主仍能重新进入完整 Rust 云词库入口，迁移 owner 不清晰。
- 复制 iOS App 的 Swift 文件选择流程到 Go。这样会把宿主 UI 状态和文件令牌带入 Go，超出设置宿主边界。

## Consequences

iOS Go 设置宿主不再链接或调用 `msime_client_cloud_dictionary`。云词库完整 Rust ABI 仍可被 iOS 原生 App 的独立 Swift 入口使用，其他平台的迁移边界保持不变。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
