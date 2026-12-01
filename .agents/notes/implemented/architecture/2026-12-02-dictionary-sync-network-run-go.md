# Agent Note: 迁移词库同步网络轮次编排

Status: implemented

## Problem

Go 已分别实现本地运行、pull 和 publish，但状态链位置没有接入，调用方无法执行一轮完整的 capture、pull、apply、push。

## Decision

增加 `RunNetwork`，扩展状态加载的 epoch/seq/head/key_id，并按固定顺序串联本地运行、事件 pull、远端 apply 和一批 publish。发布成功后吸收本机操作并推进链头。

## Alternatives considered

- **继续让服务层分步骤调用。** 会让不同宿主产生不同的崩溃和竞争顺序，因此没有采用。

## Consequences

Go 核心现在有一轮可测试的网络同步状态机，WebDAV 宿主只需实现 `Get/Create` 适配器和 nonce 来源。
