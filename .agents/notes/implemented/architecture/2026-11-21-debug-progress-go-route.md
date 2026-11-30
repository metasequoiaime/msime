# Agent Note: 调试进度任务迁到 Go 路由

Status: implemented

## Problem

`debug.progress` 是 dispatcher 的可取消任务，用来验证 job queue、进度事件和增量事件。`debug.echo` 已经迁到 Go，但进度任务仍让调试路径依赖 Rust。Go 端必须保留任务描述、参数边界、取消后的部分步数和事件顺序。

## Decision

Go 使用现有 `wire.Job` 的上下文、`Progress` 和 `Delta` 实现 `debug.progress`，参数继续通过 `serde.Parse` 解码，保留 100000 步和 10000 毫秒延迟上限。六个平台默认路由到 Go，`MSIME_CORE_ROUTE=debug.progress=rust` 保留回退。

## Alternatives considered

- **把进度任务留在 Rust，先只迁回显。** 这样 Go 核心仍不能独立产生调试任务事件，无法验证 Go job 生命周期，因此继续迁移这个无状态之外的纯任务入口。
- **在 Go 中直接使用 `time.Sleep` 忽略取消。** 取消期间会延迟返回并丢失 Rust 的部分步数语义，因此等待延迟时同时监听任务上下文。

## Consequences

- Go 现在可以独立回答回显和进度两个调试方法，继续保留显式 Rust 回退。
- `debug.host_call` 和 `debug.cancel_probe` 在后续切片中继续迁移，当前笔记只记录 `debug.progress` 的任务行为。
- 新增合成任务、取消和路由回归，没有触及界面、文件或真实输入。
