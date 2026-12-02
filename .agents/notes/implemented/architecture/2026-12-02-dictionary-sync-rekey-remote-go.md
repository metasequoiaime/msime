# Agent Note: 词库同步远端换钥轮次迁到 Go

Status: implemented

## Problem

换钥原语和检查点编码已经迁到 Go，但远端还缺少把旧 epoch 封口、创建新 epoch 和独占写入新检查点的顺序。没有这一步，`remove/reset` 不能安全地切换词库密钥。

## Decision

Go 先以当前序号独占创建无密钥 `seal` 事件，计算新链头，再创建下一 epoch 目录并写入用新 `DataKey` 加密的检查点。任一步事件编号竞争都返回可重试的 contention，检查点创建使用同一 WebDAV 独占创建语义。结果返回新 epoch、序号和链头，调用方随后更新本机状态文件。

## Alternatives considered

- **先写检查点再封口。** 其他设备可能在封口前读到不属于日志的孤立检查点，破坏日志唯一决定状态的约束，因此没有采用。
- **复用普通 `RunNetwork` 发布操作。** 普通轮次只发布 ops 事件，不会跨 epoch 换密钥，无法保证新检查点和 seal 的顺序，因此没有采用。

## Consequences

Go 已具备远端换钥的原子顺序和竞争检测。状态文件换 key、撤销设备、重写本机词库以及 `remove/reset` 返回的完整 run 结果仍由后续路由切片接入。
