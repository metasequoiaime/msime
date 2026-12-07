# Agent Note: Go 接管专用英文输入守卫

Status: implemented

## Problem

专用英文模式下，数字等不会生成英文候选的输入仍会进入 `libmsime_engine`。Linux 的 NSGo 输入会话已经能通过 Go wire 驱动，这些输入可以在 Go 侧完成，不必为每个数字进入 Rust。

## Decision

`core/input` 新增 `englishSession` wrapper，在专用英文模式下接管 ASCII 数字的吞键守卫，并保留现有字母、标点、候选、学习和预编辑路径。模式状态仍先由底层会话正式校验，失焦后清除 Go 侧模式缓存。英文字母必须继续进入底层会话，否则会丢失英文词典候选、在线候选和学习语义。

## Alternatives considered

把专用英文的候选查询和学习一并复制到 Go 可以彻底移除这条输入路径的 Rust 调用，但会复制英文词库格式、排序和学习事务，因此不在这个切片采用。

让数字也继续调用底层会话可以少写一个 wrapper，但会保留已经能在 Go 侧判定的 Rust 吞键路径，因此不采用。

## Consequences

Go-only 输入会话中的专用英文数字守卫不再进入 Rust，字母、标点、候选和学习保持原有行为。后续要迁移英文预编辑，必须先提供不复制数据库格式的 Go 候选查询边界。当前验证覆盖 Go 输入和引擎 wrapper 单测，未运行真实动态库、Linux 编辑器或设备验收。
