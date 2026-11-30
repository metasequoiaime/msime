# Agent Note: Go 编排词库快照的目录换入

Status: proposed

## Problem

Go 负责桌面快照队列、本机版本、经 Engine C ABI 暂存、丢弃和实际目录换入。桌面设置进程仍通过 host-api 持有激活期间的独占维护租约并迁移 Engine 数据，无法只通过 Engine C ABI 完成快照流程。

## Proposal

Go 从安装版本或已选中的受信资源代次选择清单，将经过完整性检查的记录流送入 `msime_engine_snapshot_stage`。Engine 负责读写 SQLite、复核源日志修订号、把应保留的输入记录与习惯并入暂存代次并关闭连接。Go 在同一份独占维护租约有效时执行目录换入，活动用户目录和词库目录须使用租约绑定的句柄。

换入只移动目录内容，保留租约锁文件和通向嵌套活动根或资源根的目录。每个活动根中创建独占的私有备份，保留相同文件系统内的 rename，并防止上层根换入时搬走一个嵌套根的备份。所有移动成功后才换入激活回执。出错时逐条逆序回滚，失败的回滚保留仍装有旧数据的备份。后续激活不会删去这些旧备份。

桌面端已从 Go 调用 Engine 暂存。临时的 `msime_client_snapshot_publish_staged` 接收已暂存目录，检查源版本并复用 Rust 激活作用域，再交给 Go 换入，见[暂存 ABI](../../implemented/architecture/2026-11-20-engine-snapshot-stage-abi.md)和[词库快照激活绑定目录句柄](../../implemented/bug-fix/2026-10-09-snapshot-activation-directory-binding.md)。最终由 Engine ABI 提供同一作用域，届时删除这个过渡入口。

## Alternatives considered

- 整体持有现有 host-api 句柄。它已经覆盖输入记录携带和事务回滚，适合旧宿主继续使用，但让新桌面进程无法仅依赖 Engine 与 Go。
- 在 Go 打开词库日志或经绝对路径搬移文件。纯 Go 部署更直接，但会复制 Engine 的 SQLite 语义，或者在目录换名后将新数据写进并未取得租约的目录。

## Acceptance criteria

- 设置进程能通过 Go 完成暂存、换入与取消，使用签入当前版本的资源锁校验字节和内容代次。
- 沿用云端应用和本机备份各自的学习数据保留规则，维护锁繁忙和源修订号变化时均不修改活动数据。
- 新旧 host 在合成数据上对照成功换入、嵌套目录、目录改名、部分换入失败、回滚失败与崩溃后回执恢复。

## Risks

- 活动目录可以嵌套。用路径重新打开刚锁住的根、整根改名或递归清理非空备份都可能破坏活动状态或唯一的旧数据。
- Engine 需要在独占租约范围内关闭缓存连接。Windows 上打开的 SQLite 文件会阻止更名。

## Related decisions

- [Engine 词库快照暂存 ABI](../../implemented/architecture/2026-11-20-engine-snapshot-stage-abi.md) 定义交给 Engine 的记录流，本篇接续暂存结果的生命周期。
- [快照激活绑定目录句柄](../../implemented/bug-fix/2026-10-09-snapshot-activation-directory-binding.md) 与 [快照激活回执绑定父目录句柄](../../implemented/bug-fix/2026-10-10-snapshot-activation-receipt-parent-handle.md) 约束原有目录与回执对象，Go 接入继续沿用。
- [词库快照队列边界](../../implemented/architecture/2026-11-20-snapshot-queue-go-boundary.md) 负责请求、入列摘要和状态，激活成功后由现有队列推进终态。
