# Agent Note: Go 编排词库快照的目录换入

Status: implemented

## Problem

Go 已负责快照队列、本机版本、暂存与目录换入，但还要通过 Host API 复核活动代次和合并学习数据。旧激活会为内部传递生成两份临时 NDJSON，落盘后立即重新解析。同一代次里的 SQLite 和目录租约属于 Engine，动态库边界也需要借出原来打开的目录。

## Decision

ABI 1.22 的 `msime_engine_snapshot_activate` 接收活动与暂存路径、准备时的源摘要、允许的方案和学习保留策略。Engine 在独占租约内核对带目录身份的源日志摘要，探测暂存代次，携带本机学习后关闭缓存连接。发布回调借用活动与暂存目录，用 Go 执行换入。旧原生宿主复用 Engine 的类型化学习合并，继续使用自己的目录发布事务。

整份快照始终携带粤语词，云端换入另外保留新世纪五笔、学习调权、删除、选词计数及输入习惯。学习记录按已有快照规则投影，跳过读不出的类别，校验原来的总大小和记录数限制。导出与合并共用投影及 wire 行编码，内部合并直接使用类型化记录。

Go 保留锁文件和通向嵌套活动根或资源根的目录。每个活动根在同一文件系统内建立独占备份。所有数据移入后才换入激活回执。出错时逐条逆序回滚，仍装有旧数据的备份保留供恢复。

## Alternatives considered

- 保留 Host API 的全部准备与激活句柄。原生宿主可继续使用那些入口，桌面 Go core 需要通过 Engine ABI 部署，因此桌面路径切走。
- 在 Go 打开词库日志或经绝对路径重新打开目录。这样需要复刻 SQLite 合并规则，而且目录改名时路径可能已经指向另一处。Unix 继续借用 Engine 已打开的描述符。
- 把临时 NDJSON 的读写迁移到 Engine。这样可以保留旧内部文件检查，但会增加授权路径和磁盘写入，类型化合并可以直接复用同一份记录约束。

## Consequences

新版桌面动态库只需 Engine ABI 完成暂存和激活。Host API 删除两个桌面过渡发布入口，保留原生宿主仍在调用的准备、激活与丢弃接口。较旧的引擎动态库继续使用原生宿主回退。

Go 与 Engine 的激活边界验证覆盖实际动态库往返、源版本变化、租约繁忙、学习记录保留及回执落盘。目录绑定、换入回滚和失败后备份保留沿用已有行为测试。

## Related decisions

- [Engine 词库快照暂存 ABI](2026-11-20-engine-snapshot-stage-abi.md) 定义暂存结果与记录流。
- [快照激活绑定目录句柄](../bug-fix/2026-10-09-snapshot-activation-directory-binding.md) 与 [快照激活回执绑定父目录句柄](../bug-fix/2026-10-10-snapshot-activation-receipt-parent-handle.md) 约束目录与回执的发布时序。
- [词库快照队列边界](2026-11-20-snapshot-queue-go-boundary.md) 负责请求、入列摘要和状态。

## Superseded

Engine ABI 1.22 的激活门面已由[移除 Engine 快照激活 Rust 门面](../simplification/2026-12-01-remove-engine-snapshot-activation-rust.md)取代。Host API 的激活实现和目录事务继续有效。
