# Agent Note: 候选皮肤配色清单由 Go 校验

Status: implemented

## Problem

Go 基础皮肤扫描只读取候选窗的八个基础配色字段，其他候选配色字段会被静默忽略，错误类型也不会像 Rust 一样拒绝。这样 Go 路径返回的目录条目可能丢失宿主实际读取的配色，或把 Rust 会拒绝的清单列为有效。

## Decision

Go 扫描完整读取 `[candidate.dark]` 与 `[candidate.light]` 的候选配色、透明度、选中条开关和菜单配色。颜色字段执行与 Rust 相同的字符和 80 字节限制，透明度限制在 0 到 1，错误类型、非对象的候选明暗表和菜单表返回 `invalid candidate colors`。

## Alternatives considered

继续把 `candidate` 整段交给 Rust 可以保留完整校验，但会让已经具备对应 Go 类型的候选配色继续走不必要的回退。只读取新增字段而保持错误类型静默，会继续产生 Go 与 Rust 的有效性差异。没有选择这两条路。

## Consequences

候选皮肤的完整配色可由 Go 目录扫描保留，服务路由和主题解析不必因这些字段回退 Rust。未知配色键仍由 TOML 解码层忽略，图片和高级候选窗资源仍按各自切片保留 Rust 回退。
