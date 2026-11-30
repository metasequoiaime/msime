# Agent Note: 云词库快照文件恢复上传迁到 Go

Status: implemented

## Problem

`snapshot_inspect`、`snapshot_queue` 和 `snapshot_version` 已由 Go 处理，但 `snapshot_restore` 仍由 Rust 直接重检私有快照文件并调用账号服务上传。恢复上传的请求形状、摘要核对、文件边界和服务错误码必须与 Rust 保持一致，否则同一份备份会在不同宿主得到不同结果。

已有的快照迁移笔记把完整恢复与 Engine 暂存、激活放在一起评估，认定组合改动验证范围过大。本次只接管不依赖 Engine 的文件重检和网络上传，队列处理与本机词库激活继续沿用 Rust/现有 Go `snapshot_queue` 边界。[快照检查迁移](2026-11-20-snapshot-inspect-go-route.md)

## Decision

Go 在 `snapshot_restore` 入口校验 `request` 和绝对路径，复用 `core/dictionary/snapshot.Inspect` 完整校验快照并比较 `fileSha256`。校验失败统一返回 `account_invalid`，不建立网络客户端。

`core/account.BackendClient.RestoreDictionarySnapshotFile` 重新以私有文件方式打开快照，限制文件大小为 512 MiB，通过 `PUT /v1/users/me/dictionary/snapshot?revision=N` 以 `application/x-ndjson` 流式发送，令牌只放在本次请求的 Authorization 头。响应必须是 JSON，`reset` 必须为真且返回 revision 必须前进，否则返回 `account_unavailable`。HTTP 状态和服务错误码沿用账号客户端的统一映射。

`snapshot_restore` 在 macOS、Linux、Windows、Android、iOS 和 HarmonyOS 默认进入 Go，`MSIME_CORE_ROUTE=snapshot_restore=rust` 仍可回退 Rust。Go 不复制 Engine staging、维护租约或激活事务。

## Alternatives considered

- **把完整恢复连同 Engine 激活一起迁移。** 这样可以一次删掉更多 Rust 路径，但会把网络上传、维护租约、资源代次、暂存目录和激活回执放进同一项改动，难以在磁盘受限时完成窄范围验证，且与现有队列职责重叠，因此保留为后续切片。
- **只在 Go 中做请求和路径校验，继续让 Rust 上传。** 这不能减少生产请求对 Rust 的依赖，也会让 Go 与 Rust 各自拥有一半恢复契约，因此没有采用。

## Consequences

- 恢复上传的 Go 路径复用现有快照格式校验器和账号网络策略，文件正文不会被读入 Go 的请求缓冲区。
- Rust 仍负责本机快照队列和 Engine 激活，完整的“应用到本机”流程尚未迁移完成。
- 新增账号客户端的文件流式上传契约和跨平台路由断言，后续修改响应字段或文件上限时必须同步 Rust 客户端行为。
- 已用合成快照验证请求方法、查询参数、内容类型、授权头、正文和响应边界。未运行会触发完整 Rust/原生构建的 `scripts/verify-local.sh --quick`，因为任务期间 worktree 所在磁盘曾降至约 1.3 GiB。
