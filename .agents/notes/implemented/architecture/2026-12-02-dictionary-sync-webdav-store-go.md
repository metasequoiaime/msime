# Agent Note: 词库同步 WebDAV 存储适配迁到 Go

Status: implemented

## Problem

Go 侧已经拥有同步状态、日志和调度规则，但实际主流程仍无法使用 WebDAV 原语，只能通过 Rust 回退。现有 Go 探测客户端的鉴权、限流和 XML 列表解析没有对词库同步开放。

## Decision

`core/clipboard/webdav.DictionaryStore` 复用现有网络客户端，提供词库同步所需的 `List`、`Get`、独占 `Create`、`Mkcol` 和 `Delete`。404 映射为缺失对象，冲突返回 `created=false`，传输错误保留稳定 `CodeError`。

## Alternatives considered

- **在同步包里复制 HTTP/WebDAV 客户端。** 会重复代理、鉴权、限流、重定向和 XML 解析规则，因此没有采用。
- **直接让同步包依赖 `netx.Client`。** 会把网络策略细节耦合到无网络规则包，破坏分层边界，因此没有采用。

## Consequences

Go 同步主流程具备可注入的 WebDAV 存储原语，后续可以替换 Rust 的远端读写。同步状态、密钥串、Engine 词库和完整 run 编排仍未在本片接管。
