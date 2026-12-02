# Agent Note: 无会话云同步本地状态迁到 Go

Status: implemented

## Problem

云同步的 `status`、`set_enabled` 和 `sign_out` 只需要 `state_directory` 及可选快照队列目录，但没有目录会话、旧目录或 `session_store` 时仍回退 Rust。

## Decision

没有会话来源时，Go 使用空账号身份调用现有 `core/cloudsync` 状态操作。`status`、`set_enabled` 和 `sign_out` 走 Go，`run`、`commit`、`import_legacy` 的未覆盖分支和快照操作继续保持原有边界。

## Alternatives considered

继续让无会话状态请求回退 Rust 能保持过渡范围最小，但同样的本地状态文件会因调用方是否携带目录会话而使用两个 owner，因此没有采用。接管完整云同步会把网络、快照激活和账号编排混入本地状态切片，因此没有采用。

## Consequences

键盘等没有登录会话来源的调用方也由 Go 统一处理本地云同步状态。账号身份不可用时，状态对账不绑定用户，完整网络同步和快照处理仍由原有实现负责。

## Verification

运行 `go test ./core/svc -run 'TestCloudSync(StatusWithoutSession|UnboundStateOperations)' -count=1`、`go vet ./core/svc`、笔记门禁和差异检查。未启动完整 Rust/native 构建。
