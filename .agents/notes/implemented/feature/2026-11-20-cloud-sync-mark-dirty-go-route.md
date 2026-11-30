# Agent Note: 云同步本地标记迁到 Go

Status: implemented

## Problem

`cloud_sync` 包含账号会话、网络同步、设置合并、词库快照和失败退避。完整迁移不能拆成一个无状态转发，但 `mark_dirty` 只在共享状态文件中增加分类代数，不需要账号、网络或 Engine。

## Decision

六个平台的 `cloud_sync` 路由由 Go 处理 `mark_dirty`、`dictionary_reset` 和只读 `peek`。Go 在 `<state_directory>/cloud-sync/state.lock` 内读取并校验有界状态文件，开关关闭时返回 `{marked:false}`，开关开启时只增加指定分类的 `generation` 并原子写回。`dictionary_reset` 会读取绑定账号，在请求带快照队列目录时先取消该账号排队中的云端快照，再清除词库的待激活记录，`peek` 返回与 Rust 相同的状态展示结构。`status`、`run`、`commit`、`sign_out` 和旧状态导入继续回退 Rust。iOS、HarmonyOS 现在复用同一无网络子集，复杂同步动作仍保留 Rust。

## Alternatives considered

把整个云同步状态机迁到 Go 会复制账号身份对账、网络会话、四类合并策略和词库快照激活，不能由这一条无网络切片证明正确。继续把 `mark_dirty` 留在 Rust 会让键盘扩展的简单跨进程标记仍依赖 Rust 调度，因此采用只迁本地标记操作并保留复杂动作回退。

## Consequences

六个平台的本地状态查看、改动标记及学习重置不再经过 Rust，状态锁、大小限制和原子写入保持不变。带快照队列的学习重置复用 Go 快照取消和状态文件实现，取消失败时保持 Rust 的 `cloud_sync_storage` 错误边界。云同步的账号、网络和 Engine 语义仍由 Rust 所有，后续可继续按无网络子操作拆分。

## Verification

新增启用/关闭状态、代数递增、带快照队列取消绑定账号、服务回退和六平台 Router 路由测试。通过相关 Go 普通/race/vet、仓库 quick 门禁、路由生成、笔记校验和 `git diff --check`。
