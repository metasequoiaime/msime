# Agent Note: 云词库账号动作接管可选包装字段

Status: implemented

## Problem

`cloud_dictionary` 的账号词库动作本身已经由 Go 账号会话和网络客户端实现，但入口只要携带 `legacy_directory`、`options` 或 `snapshot_directory` 就整体回退 Rust。设置页和原生宿主会复用这些字段承载快照或旧会话信息，导致同一条不需要快照状态的账号动作仍依赖 Rust，Go 的路径与账号会话接管范围不完整。

## Decision

Go 入口继续把 `session_store` 和快照操作交给 Rust。使用目录会话的账号动作允许同时携带可选的 `legacy_directory`、对象形式 `options` 和绝对的 `snapshot_directory`。`legacy_directory` 先通过现有的 `AdoptLegacyAccountSession` 接管旧会话，随后复用 Go 的账号客户端处理列表、目录、增删改、导入导出、候选调频和固定排位。可选包装字段只做 Rust 同样的类型与路径校验，账号动作不会读取或写入快照目录。

快照操作仍按操作名回退 Rust。它们依赖 HostOptions、临时目录、持久快照预览和队列状态，不能因为请求同时拥有目录会话就绕过快照状态机。

## Alternatives considered

- **继续让所有包装字段走 Rust** — 能避免边界判断，但已经具备完整 Go 账号实现的普通动作仍保留 Rust 依赖，旧会话迁移也不能在 Go 侧统一完成，因此没有采用。
- **在 Go 中复制快照状态机** — 可以进一步减少回退，但会重复快照文件、队列、Engine 激活和移动端存储协议，超出本片的账号动作边界，因此保留 Rust。

## Consequences

- **收益**：带合法可选包装字段的账号云词库动作现在由 Go 校验、接管旧会话并执行网络请求，错误边界与无包装字段的 Go 路径一致。
- **代价与已知上限**：`session_store` 和所有快照操作仍需要 Rust。后续要迁移它们必须单独覆盖宿主存储、快照目录和 Engine 激活语义。

## Verification

`go test ./core/svc ./core/account` 覆盖目录会话、可选包装字段、快照回退和无网络错误路径。
