# Agent Note: 将同步状态加载为 Go capture 状态

Status: implemented

## Problem

Go 的 capture/apply 规则只能接收测试内存状态，无法读取当前 Rust 客户端已经写下的同步状态文件，迁移过程中不能复用已有本地状态。

## Decision

增加 `LoadCaptureState`，严格读取状态元数据、outbox、applied、unappliable、账本记录、设备确认位置和删除保护，并保留账本记录的事件序号。`ParseLedgerRecords` 同时补齐此前漏掉的 `Record.Seq`。

## Alternatives considered

- **重新从本机词库开始建立状态。** 会丢失共享账本和待发送操作，无法安全接管已有安装，因此没有采用。
- **先实现完整网络 run 再处理状态加载。** 完整 run 的每个入口都依赖同一状态转换，先收口加载契约更容易逐步接线。

## Consequences

后续 Go 本地 capture/apply 编排可以直接接管 Rust 状态文件，账本墓碑回收也能使用正确的事件序号。
