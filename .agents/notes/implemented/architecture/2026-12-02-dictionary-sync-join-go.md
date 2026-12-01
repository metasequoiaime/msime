# Agent Note: 将同步首次加入和删除恢复规则迁到 Go

Status: implemented

## Problem

Go 已能读取同步状态，但第一次把本机词库接入共享状态、以及用户放弃批量删除时的恢复规则仍没有独立实现。

## Decision

增加 `JoinLocal` 和 `RestoreLocal`。首次加入保留共享已有词条，将共享没有的本机词条按时钟写入 outbox，并建立 applied 集合。恢复操作按当前本机词库收缩 applied 后清除删除保护。

## Alternatives considered

- **在宿主路由中直接改状态 map。** 会绕过同步核心的容量和 HLC 规则，因此没有采用。

## Consequences

本地 run 接线可以在不触碰 Rust 状态结构的情况下完成首次加入和删除恢复。
