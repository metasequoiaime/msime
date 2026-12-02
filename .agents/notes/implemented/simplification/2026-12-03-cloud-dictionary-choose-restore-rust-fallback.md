# Agent Note: 收口云词库选择恢复的 Rust 回退

Status: implemented

## Problem

`snapshot_choose_restore` 需要宿主打开原生文件选择器并保存恢复令牌。`session_store` Go 路径没有文件选择器，却仍把该动作转给 Rust。

## Decision

`session_store` 模式下的 `snapshot_choose_restore` 直接返回 `snapshot_unavailable`，不调用 Rust。原生宿主继续在宿主层选择文件并调用 `snapshot_restore_preview_file`。

## Alternatives considered

继续回退 Rust 会保留不具备原生选择器的无效路径。让 Go 引入平台文件选择器会越过宿主边界，因此不新增选择器或令牌状态。

## Consequences

无原生文件选择器的会话稳定返回不可用，Rust 不再收到该动作。macOS 等原生宿主的选择和预览流程保持不变。

## Verification

新增测试断言 session store 的选择恢复请求返回 `snapshot_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、笔记门禁和差异检查。
