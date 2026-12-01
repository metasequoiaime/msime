# Agent Note: 词库同步探测错误映射迁到 Go

Status: implemented

## Problem

WebDAV 探测返回的底层错误码仍在服务路由里映射为同步入口错误码。后续 Go 同步主流程处理相同错误时若重新编写，会出现错误分类不一致。

## Decision

`core/dictionary/sync.ProbeErrorCode` 持有探测错误到 `dictionary_sync_*` 入口错误的映射。服务路由继续负责识别 `webdav.CodeError`，只把底层 code 交给共享规则。

## Alternatives considered

- **继续在路由中维护映射。** 当前只有一个调用点，但网络探测和同步主流程会各自复制错误语义，因此没有采用。
- **把 WebDAV 错误类型移进同步包。** 会让无网络的同步规则包依赖传输层类型，破坏分层边界，因此没有采用。

## Consequences

错误码分类可以由同步包和服务入口共同复用，传输层类型仍留在 WebDAV 包，边界保持无网络规则与网络实现分离。
