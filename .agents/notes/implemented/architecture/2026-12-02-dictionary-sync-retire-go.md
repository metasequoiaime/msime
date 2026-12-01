# Agent Note: 词库同步 retire 设备规则迁到 Go

Status: implemented

## Problem

事件 payload 的 retire 列表虽然已限制数量，但无效设备编号和当前写入设备仍需在事件重放时过滤。后续 Go 重放若直接使用列表，会错误移除设备或写入无效设备。

## Decision

`ParsePayload` 只保留 32 位小写十六进制且不等于 payload 写入设备的 retire 编号，保持 Rust 应用事件时的过滤语义。

## Alternatives considered

- **把原始 retire 列表交给 Replica。** 会让共享状态层承担事件 payload 清洗职责，且容易漏掉自身设备过滤，因此没有采用。
- **遇到一个无效 retire 就拒绝整个 payload。** Rust 会逐项过滤，拒绝整包会改变兼容性，因此没有采用。

## Consequences

Go 事件 payload 交给 Replica 前已经完成 retire 清洗，设备状态不会被无效编号污染。payload 解密和事件链仍由后续流程负责。
