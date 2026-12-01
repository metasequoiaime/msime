# Agent Note: 迁移词库同步 push 序号竞争

Status: implemented

## Problem

Go 已能编码待发送事件，但没有独占创建下一个序号、识别其他设备抢先写入并返回重试信号的 publish 核心。

## Decision

增加 `EventCreator`、`PublishNext` 和 `PublishResult`。发布只取 outbox 的第一批，使用 `EventPath` 独占创建，成功返回新链头，目标已存在时返回 `Contended` 且不修改本地结果。

## Alternatives considered

- **在 WebDAV 适配器里隐藏重试和状态修改。** 会让链账本无法在抢占失败后先 pull 再重试，因此没有采用。

## Consequences

后续完整 run 可以把 `PublishNext` 放进 pull/push 循环，正确处理多设备同时写入。
