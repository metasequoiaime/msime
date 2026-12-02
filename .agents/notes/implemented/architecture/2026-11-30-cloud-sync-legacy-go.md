# Agent Note: 云同步本地状态接管旧目录会话

Status: implemented

## Problem

云同步的 `status`、`set_enabled` 和 `sign_out` 只在目录会话没有 `legacy_directory` 时进入 Go。旧版本会话目录存在时，这三个只读或本地状态操作仍整体回退 Rust，即使账号会话和旧文件接管已经在 Go 账号服务中可复用。

## Decision

Go 对 `cloud_sync` 的 `status`、`set_enabled` 和 `sign_out` 接受合法的 `legacy_directory`。入口校验当前目录和旧目录均为绝对路径且不超过 16 KiB，随后用 `account.AdoptLegacyAccountSession` 按无覆盖规则接管旧会话，再复用现有 Go 账号身份读取和云同步状态事务。

`run`、`commit`、移动端 `session_store`、Android 旧状态导入和快照队列相关编排继续回退 Rust。旧目录只改变三个本地状态操作的会话来源，不扩大 Go 对完整云同步状态机的所有权。本篇收窄了[云同步目录状态移除网络 Rust 回退](2026-11-21-cloud-sync-local-state-fallback-removal.md)中旧目录仍回退的边界。

## Alternatives considered

- **继续让旧目录的三个操作回退 Rust** — 可以保持已有边界，但会让已具备旧会话接管能力的 Go 账号服务无法覆盖同一目录会话的本地云同步状态，因此没有采用。
- **同时迁移带旧目录的 `run` 和 `commit`** — 能减少更多 Rust 调用，但这两项还涉及网络同步编排、宿主写回、快照队列和提交代次，超出本片的本地状态事务边界，因此保留 Rust。

Android 旧 `SharedPreferences` 的 `import_legacy` 已由 [Android 云同步旧状态导入迁到 Go](2026-12-02-cloud-sync-import-android-go.md) 补齐，`run`、`commit` 和快照激活事务仍保持 Rust owner。

## Consequences

- **收益**：旧版本账号目录在状态查询、开关更新和退出清理时与当前目录会话使用同一套 Go 账号和状态文件实现，合法旧目录不会再触发 Rust 业务回退。
- **代价与已知上限**：移动存储、完整同步、提交和 Android 旧状态迁移仍依赖 Rust。旧目录的账号接管只发生在这三个本地状态操作中。

## Verification

`go test ./core/svc ./core/cloudsync ./core/account` 覆盖旧目录三种本地状态操作、非法旧目录拒绝、完整 `run` 保留 Rust 回退和现有云同步状态事务。
