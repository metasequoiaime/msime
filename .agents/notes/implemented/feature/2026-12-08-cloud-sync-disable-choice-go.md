# Agent Note: 云同步关闭并保留本机选择迁到 Go

Status: implemented

## Problem

云同步的完整 `run` 和 `commit` 仍需要 Rust 的网络、Engine 和宿主写入编排，但 `run` 的 `choice:"disable"` 分支只对齐登录账号并更新状态文件，不联网、不读设置、常用语或词库，却仍被整个 `CloudSyncEngine` 接管。

## Decision

Go 在目录会话和 `session_store` 两种会话来源下处理 `run` 的 `choice:"disable"`。它要求当前登录账号，检查云端清空标记和同步开关，保留本机数据，清除待选择状态并写入 `disabled_on_cloud_cleared`。其他 `run` 选择和 `commit` 继续使用完整同步 Engine。

## Alternatives considered

继续把整个 `run` 请求交给 Rust 可以避免拆分操作，但会让不联网的状态变更继续依赖完整 Rust 编排。把所有同步 `run` 一次迁到 Go 会复制网络状态机、Engine 文件事务和宿主写入顺序，因此本切片只收窄纯状态分支。

## Consequences

用户选择「关闭同步，保留本机」时 Go 可以独立完成状态更新，目录会话和注入会话的行为一致。完整同步运行仍保留原有 Engine 边界，状态文件格式和错误码保持不变。

## Verification

通过 `go test ./core/cloudsync ./core/svc -run 'CloudSync|Disable' -count=1`。完整仓库门禁和 PR 验证在提交前执行。
