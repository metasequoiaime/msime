# Agent Note: 收口云词库恢复取消的 Rust 回退

Status: implemented

## Problem

`cloud_dictionary` 的 `snapshot_restore_cancel` 只清理宿主持有的原生文件选择状态。`session_store` Go 路径没有这份宿主状态，却仍把该动作转给 Rust，导致不具备原生选择器的会话继续依赖旧的 Rust owner。

## Decision

`session_store` 模式收到 `snapshot_restore_cancel` 时直接返回 `snapshot_unavailable`，不调用 Rust。macOS 等拥有原生文件选择器和恢复状态的宿主继续在宿主层处理取消，不经过这条 Go 会话入口。

## Alternatives considered

继续转发 Rust 可以保留历史兼容路径，但会让没有原生恢复状态的会话保留无效的 Rust 依赖。让 Go 维护一份与 macOS 文件令牌重复的状态会越过宿主文件选择边界，因此不新增 Go 状态。

## Consequences

无原生恢复状态的 session store 请求稳定返回不可用并保持 Rust 未调用。原生宿主的取消行为不变，真实文件恢复路径仍由宿主和 `snapshot_restore_file` 处理。

## Verification

新增测试断言 session store 的 `snapshot_restore_cancel` 返回 `snapshot_unavailable` 且 Rust 未被调用。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、笔记门禁和差异检查。
