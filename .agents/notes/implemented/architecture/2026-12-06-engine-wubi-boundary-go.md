# Agent Note: 五笔查码文本边界迁到 Go

Status: implemented

## Problem

五笔查码的 ABI 包装在 Engine 读取码表前才检查文本长度和控制字符。Go 已经拥有设置页查码路由，但明显无效的文本仍会进入 Rust。

## Decision

Go `engine-go` 在 `WubiCodes` 入口先拒绝超过 4 KiB、NUL 和控制字符。合法文本继续调用 ABI 1.13，由 Engine 读取当前资源代次和码表并返回原 JSON。Go 不读取码表，也不复制资源代次选择、截断规则和码表排序。

## Alternatives considered

- **把五笔码表读取迁到 Go。** 这会复制 Engine 代次、用户码表和排序规则，破坏唯一数据 owner，因此没有采用。
- **继续把所有文本交给 Engine。** 这样 Go 路由不能拥有明显无效输入的稳定边界，因此没有采用。

## Consequences

无效文本在 Go 中直接失败，合法查询行为和 ABI 不变。后续若修改码表文本上限或控制字符规则，必须同步 Go 边界测试和 Engine C API 校验。

验证覆盖 Go 全量测试、`vet`、`race`、边界单测、笔记门禁和差异检查。
