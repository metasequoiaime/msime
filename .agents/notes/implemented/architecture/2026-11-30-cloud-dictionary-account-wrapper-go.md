# Agent Note: 云词库账号动作接管可选包装字段

Status: implemented

## Problem

`cloud_dictionary` 的账号词库动作本身已经由 Go 账号会话和网络客户端实现，但入口只要携带 `legacy_directory`、`options` 或 `snapshot_directory` 就整体回退 Rust。设置页和原生宿主会复用这些字段承载快照或旧会话信息，导致同一条不需要快照状态的账号动作仍依赖 Rust，Go 的路径与账号会话接管范围不完整。

## Decision

注入式 `session_store` 继续交给 Rust。使用目录会话的账号动作允许同时携带可选的 `legacy_directory`、对象形式 `options` 和绝对的 `snapshot_directory`。`legacy_directory` 先通过现有的 `AdoptLegacyAccountSession` 接管旧会话，随后复用 Go 的账号客户端处理列表、目录、增删改、导入导出、候选调频和固定排位。普通账号动作只校验可选包装字段的类型与路径。单种词库的 `export_file` 要求提供 `snapshot_directory`，从与文本导出相同的端点流式下载到这个目录的私有文件。同一轮下载中校验正文非空、UTF-8 完整、不含 NUL，且不超过 384 MiB。校验后复制到目标旁的私有暂存文件，以支持跨卷保存。通过刷新锁内的登录代次核对后，原子替换目标。进程异常退出留下的 `.msime-export-*` 普通文件，下一次导出时按一小时期限清理。

完整备份的 `snapshot_export_file` 共用流式下载和私有暂存流程，上限为 512 MiB。Go 对已打开的暂存文件校验 NDJSON、正文摘要和记录配对，再核对登录代次并替换目标。回执提供原来的文件名和公开元数据。其余快照操作仍按操作名回退 Rust。预览和本机应用依赖 HostOptions、快照队列和 Engine 激活。

## Alternatives considered

- **继续让所有包装字段走 Rust** — 能避免边界判断，但已经具备完整 Go 账号实现的普通动作仍保留 Rust 依赖，旧会话迁移也不能在 Go 侧统一完成，因此没有采用。
- **在 Go 中复制快照状态机** — 可以进一步减少回退，但会重复快照文件、队列、Engine 激活和移动端存储协议，超出本片的账号动作边界，因此保留 Rust。

- **复用文本导出再写文件。** 实现更短，也能沿用原来的校验，但单种词库和完整备份分别可能在内存中保留 384 MiB 和 512 MiB。流式校验后才复制到目标旁，可减少内存开销，并避免无效下载覆盖原文件。

## Consequences

- **收益**：带合法可选包装字段的账号云词库动作现在由 Go 校验、接管旧会话并执行网络请求，错误边界与无包装字段的 Go 路径一致。
- **代价与已知上限**：`session_store` 及备份导出以外的快照操作仍需要 Rust。后续迁移需要覆盖宿主存储、快照目录和 Engine 激活语义。

## Verification

`go test ./core/svc ./core/account` 覆盖目录会话、可选包装字段、快照回退和无网络错误路径。文件导出覆盖跨块的 UTF-8、长度上限、截断下载、成功回执、异常退出留下的中转文件清理，以及登录变更或下载失败时原文件保留。

`go test ./core/dictionary/snapshot ./core/svc` 覆盖完整备份导出、NDJSON 单行上限、公开回执字段、损坏和截断响应，以及退出登录时保留原文件。
