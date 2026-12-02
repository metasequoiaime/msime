# Agent Note: Linux 与 Windows 常用语入口切到 Go

Status: implemented

## Problem

`common_phrases` 的 Go 存储、动作校验和 macOS/Android 差分已经完成，但 Linux 和 Windows 的路由仍继续进入 Rust。两套平台使用同一份本地常用语文件契约，入口覆盖范围因此不一致。

## Decision

Linux 和 Windows 的 `common_phrases` 默认路由切到现有 Go handler，保留 `MSIME_CORE_ROUTE=common_phrases=rust` 的显式回退。路由回归覆盖两个平台的默认 Go owner、合成目录上的 `load` 响应和显式 Rust 回退。平台差分语料在对应环境录制后再补充，当前不把本地路由测试当作跨平台字节差分证明。

## Alternatives considered

- **继续让 Linux 和 Windows 使用 Rust。** 可以等待平台语料再切换，但会让已有跨平台 Go 存储长期只覆盖部分桌面宿主，因此没有继续保留旧范围。
- **复制两套平台专属 Go 存储。** 常用语文件契约与 Go 现有实现相同，重复实现会增加锁和格式分叉，因此没有采用。
- **删除 Rust 回退。** Linux/Windows 仍需显式回滚以便平台差分和宿主故障排查，保留现有按方法回退入口。

## Consequences

Linux 和 Windows 默认不再经 Rust 调度常用语本地读写。对应平台仍需补录 P2 语料并完成差分回放，直到补录前，验证范围只包含 Go handler 单测、路由回归和已有 macOS/Android 差分结果。
