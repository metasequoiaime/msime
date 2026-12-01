# Agent Note: 迁移词库同步事件拉取和账本合并

Status: implemented

## Problem

Go 只有单个事件解码能力，没有按当前链头顺序读取 WebDAV 事件、处理封口、更新设备确认位置和合并 LWW 记录的流程。

## Decision

增加 `PullEvents` 和 `EventRemote`，按事件上限读取连续路径，复用事件解码、哈希链和 Replica 合并规则，封口事件停止本轮读取。

## Alternatives considered

- **在宿主层直接循环 WebDAV 文件并修改 Replica。** 会重复链校验和设备确认规则，因此没有采用。

## Consequences

远端事件拉取的无状态核心已进入 Go，宿主只需提供 `Get` 适配器和当前密钥集合。
