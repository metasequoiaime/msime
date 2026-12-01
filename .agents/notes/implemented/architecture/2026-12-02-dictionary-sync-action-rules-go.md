# Agent Note: 词库同步动作边界规则迁到 Go

Status: implemented

## Problem

同步入口的操作名、触发器、设备编号和未知字段校验仍写在服务路由中。后续原生宿主或 Go 同步主流程复用入口时，会重复维护动作白名单和设备编号边界。

## Decision

`core/dictionary/sync.ValidAction` 负责解析并校验 `probe`、`run`、设备动作、状态动作，以及 Rust 当前允许的触发器和确认字段。服务路由使用同一结果决定是否进入 probe、缺少身份短路或 Rust 回退。

## Alternatives considered

- **继续让路由独自校验动作。** 当前调用链较短，但其他 Go 入口会复制同一白名单，因此没有采用。
- **让共享包直接执行动作。** 动作执行依赖网络、私有目录、密钥和 Rust 调用，超出纯请求边界，因此没有采用。

## Consequences

动作契约在 Go 包中有单独测试，入口路由的非法请求拒绝行为保持一致。网络探测、状态读写和同步执行仍在服务/Rust 边界内。
