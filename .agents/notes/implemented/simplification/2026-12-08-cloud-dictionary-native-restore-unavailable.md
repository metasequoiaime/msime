# Agent Note: 云词库原生恢复动作统一返回不可用

Status: implemented

## Problem

Host API 的云词库契约把 `snapshot_restore_native`、`snapshot_restore_cancel` 和 `snapshot_choose_restore` 定义为宿主文件选择流程专用动作，并明确返回 `snapshot_unavailable`。Go 路由的目录模式仍在注入 `CloudDictionaryEngine` 时把这些动作传给原生边界，形成了与契约不一致的 Rust 路径。

## Decision

Go 在目录模式和 `session_store` 模式统一将三个原生恢复动作返回为 `snapshot_unavailable`。macOS 宿主继续在文件选择完成后调用受支持的文件恢复动作，云词库 Go 路由不复制宿主文件令牌状态。

## Alternatives considered

- 继续让目录模式调用 `CloudDictionaryEngine`。这会让同一个契约因会话来源不同而出现不同结果，并重新打开已被 Host API 禁止的原生恢复入口。
- 在 Go 中复制 macOS 文件令牌和恢复窗口状态。这样会越过宿主文件选择边界，引入第二份恢复状态。

## Consequences

三个动作在所有 Go 会话模式下稳定返回 `snapshot_unavailable`，不会调用 Rust 原生边界。macOS 的宿主文件恢复流程和受支持的 `snapshot_restore_file` 路径保持不变。

## Verification

- `go test ./core/svc -run 'TestCloudDictionaryNative(RestoreOperations|Boundary)' -count=1`
- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
