# Agent Note: 云同步本地状态操作走 Go

Status: implemented

## Problem

云同步已经把 `peek`、`mark_dirty` 和 `dictionary_reset` 放进 Go，但持有目录会话的 `status` 与 `set_enabled` 仍然整方法交给 Rust。这样 Go 路由只能覆盖键盘进程等不持有登录会话的调用方，设置进程的状态对账和开关操作仍依赖 Rust。

## Decision

目录会话且没有 `session_store` 或 `legacy_directory` 时，Go 通过现有 `account.Session` 读取当前身份，再由 `core/cloudsync` 在同一状态锁内完成 `status` 对账和 `set_enabled` 状态更新。`status` 账号不一致时沿用 Rust 的清空进度、递增绑定代次和保留 `import_closed` 规则。`set_enabled` 打开时为四个分类递增待上传代数，打开或关闭都标记用户已经决定过开关。`sign_out` 清空状态并复用 Go 快照队列的取消操作。状态展示继续复用现有 Go `statusValue`，写盘继续使用 `core/base/storage`、`filelock` 和 `sjson`。

会话存储句柄、旧目录、`session_store` 或会话读取失败时保留 Rust 路由。网络服务不再是目录会话这三个本地状态操作的前置条件，具体收窄见[云同步目录状态移除网络 Rust 回退](2026-11-21-cloud-sync-local-state-fallback-removal.md)。该边界避免在 Go 还没有宿主同步编排、快照队列取消和会话存储注入能力时误接管完整云同步。

## Alternatives considered

- 继续让 `status` 和 `set_enabled` 全部回退 Rust。实现风险最低，但设置进程的两个本地状态操作无法完成 Go 迁移，也不能验证目录会话与 Go 状态文件之间的契约。
- 在 Go 中接管所有云同步操作。覆盖面更大，但 `run`、`commit`、快照队列和宿主写入仍由 Rust 负责，提前拆开会形成两套状态机和不一致的租约语义，因此暂不采用。

## Consequences

目录会话的本地状态查询、开关更新和退出清理不再需要 Rust 业务处理，仍可用 `MSIME_CORE_ROUTE=cloud_sync=rust` 整方法回退。iOS v1 的 `import_legacy` 也由 Go 处理，它只解析旧状态、计算常用语摘要并在状态锁内执行一次性导入，不读取网络、Engine 或快照队列；Android 旧状态仍回退 Rust，因为它还要结合快照激活队列判断词库游标。状态文件格式、锁和错误码保持现有契约。`run`、`commit` 以及带旧会话来源的调用仍待后续迁移，当前不能把云同步称为已完整迁移。

验证覆盖目录会话未登录时的 Go `status`、`set_enabled` 和 `sign_out`、iOS v1 状态的字段迁移与一次性接受条件、Android `import_legacy` 的 Rust 回退，以及原有无目录会话时的 Rust 回退。
