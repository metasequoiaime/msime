# Agent Note: 收口云词库原生恢复的 Rust 回退

Status: implemented

## Problem

`snapshot_restore_native` 只使用 macOS 宿主保存的本机文件令牌。`session_store` Go 路径没有原生令牌，却仍把请求转给 Rust。

## Decision

`session_store` 模式下的 `snapshot_restore_native` 直接返回 `snapshot_unavailable`，不调用 Rust。原生宿主继续在宿主层校验令牌并调用 `snapshot_restore_file`。

## Alternatives considered

继续回退 Rust 会保留没有令牌状态的无效路径。让 Go 复制 macOS 文件令牌状态会越过宿主文件选择边界，因此不新增状态。

## Consequences

无原生文件令牌的会话稳定返回不可用，Rust 不再收到该动作。macOS 原生恢复流程保持不变。

## Verification

新增测试断言 session store 的 native 恢复请求返回 `snapshot_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、笔记门禁和差异检查。
