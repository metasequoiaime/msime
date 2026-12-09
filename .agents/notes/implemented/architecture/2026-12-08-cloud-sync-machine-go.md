# Agent Note: 云同步分类状态机迁移到 Go

Status: implemented

## Problem

云同步的 Go 路由已经持有状态文件、请求校验和纯策略，但 `run/commit` 仍只能把整次编排交给 Rust。分类从读云端、读本机、选择模式、冲突重试到提交标记的状态转移因此没有 Go owner，后续迁移容易重新复制一份规则。

## Decision

新增 `core/cloudsync.SectionMachine`，按 sans-IO 的 `Step` 和 `Event` 驱动单个分类的一轮同步。状态机复用现有 Go policy，明确处理首次同步选择、云端清空、词库快照等待或丢失、空快照保护、词库上传阻塞、409 `revision_conflict` 的两次重读合并，以及本机失败和意外事件。`cloud_sync` 路由在进入网络与宿主写回前复用同一门禁，确定为 signed-out、disabled、backoff、throttled 或 busy 时直接由 Go 返回跳过结果。没有宿主待写回值的 `commit` 会由 Go 在状态锁内读取并应用 Rust 生成的 `pending.json`，带有设置文档的提交继续交给宿主边界。网络、文件、词库 Engine 和宿主写回仍由驱动注入，状态机自身不产生副作用。`LocalProbe.UploadBlocked` 作为输入的一部分补入共享 policy 类型。

## Alternatives considered

继续由 Rust 保持整段状态机可以避免新增类型，但 Go 的策略只能作为旁路复制，最终迁移会出现两套冲突和快照规则，因此不采用。

一次性把网络会话、状态文件、宿主写回和词库快照队列全部移到 Go 会跨越多个 owner，无法独立验证单轮状态转移，因此先迁移无副作用状态机。

## Consequences

Go 已能在不加载 Rust 的情况下决定单个分类下一步动作和最终结果，且确定不会执行的同步轮次和不需要宿主写回的提交已经不再进入 Rust。现有 iOS 原生 `CloudSyncEngine` 仍负责真正网络、宿主写回和带设置文档的提交，尚未替换为 Go 驱动。状态机、门禁和 pending 提交测试覆盖冲突耗尽、云端清空、词库快照生命周期、空快照保护、租约校验和异常事件。
进入这条原生边界前，Go 还会严格校验 `run` 的 `capabilities` 与 `host_inputs` 对象形状，未知字段和错误类型直接返回 `cloud_sync_invalid`，避免把畸形嵌套值交给 Rust。
当原生驱动仍承载网络编排时，Go 在状态锁内建立一次租约并把租约 ID 注入原生请求。Rust 只复用并最终释放这份租约，避免再次执行 gate 和 `begin_run`，词库编排仍沿用 Rust 的 dictionary stall 分支。
桌面请求在没有宿主写回值、皮肤库或词库快照时，已由 Go 直接完成设置与常用语的云端读写、本机应用、首次选择和状态提交。移动宿主请求继续走原生驱动，等待其宿主适配器迁移。
iOS 的 `commit` 在收到宿主保存的 `saved_native` 后，Go 已能按 pending 中的设置文档和共享偏好修订号应用共享偏好并提交进度；缺少宿主结果或不含设置文档的请求继续保留原生回退。
iOS 带 `ios_native` 的设置与常用语轮次已由 Go 计算云端模式和三方状态，下载或合并产生的键盘设置通过 `pending_commit` 交回宿主，Android/Harmony 的宿主字段仍走原生轮次。

## Verification

- `GOTOOLCHAIN=local go test ./core/cloudsync -count=1`
- `GOTOOLCHAIN=local go vet ./core/cloudsync`
- `pnpm run verify-notes`
- `git diff --check`
