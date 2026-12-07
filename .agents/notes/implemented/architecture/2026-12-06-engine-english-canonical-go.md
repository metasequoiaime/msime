# Agent Note: 英文固定词形纠错迁到 Go

Status: implemented

## Problem

英文补全请求中的固定词形恢复和受保护缩写不读取词库，却一直随完整纠错请求进入 Rust。Go 路由因此无法在没有 Engine 查询时处理这部分确定性行为，资源词库缺失时也无法区分“无需查询”和“查询失败”。

## Decision

Go `engine-go` 在 `EnglishCompletions` 入口先处理固定词形和受保护缩写。Go 保留原请求和结果 JSON，遵守显式大小写、撇号、限制数和绝对资源路径规则。无法由固定表确定的请求继续调用 ABI 1.7 的 Rust Engine 查询，词库纠错、前缀补全、权重排序和连写分词仍由 Engine 负责。

本切片不新增 ABI，也不让 Go 读取 `msime-english.db`。Go 处理的固定词形和缩写表直接对应 Rust `correction.rs` 的 `canonical` 与 `protected` 表，后续修改任一表时必须同步另一侧测试。

## Alternatives considered

- **把全部纠错和补全算法复制到 Go。** 这会复制词库权重、编辑距离、连写分词和缓存规则，容易与 Engine 产生结果分叉，因此没有采用。
- **继续把固定词形交给 Rust。** 这样 Go 仍无法拥有不依赖资源查询的确定性入口，缺词库时也会错误地进入 Engine，因此没有采用。

## Consequences

一小部分无数据库的英文纠错现在由 Go 完成，复杂词库行为继续由 Engine 统一拥有。旧库和动态、静态 Go binding 的接口不变。验证覆盖 Go 全量测试、`vet`、`race`、固定词形回归和差异检查。完整真实词库纠错与设备宿主验收仍由 Engine 测试和平台 CI 覆盖。
