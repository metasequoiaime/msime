# Agent Note: 账号流式对话 SSE 解码器迁到 Go

Status: implemented

## Problem

`account_chat_stream` 的 Go 账号层已有非流式请求，但没有可复用的 SSE 解码器。流式入口需要在任意网络分块、LF/CRLF/CR 换行、UTF-8 字符跨块和上游错误下保持 Rust 的增量与上限语义。

## Decision

在 `core/account` 增加无状态 `ChatStreamDecoder`。调用方按网络读取块喂入解码器，解码器负责 BOM、SSE `data:` 拼接、噪声字段、`[DONE]`、对话正文增量、控制字符、单事件和总字节上限。网络连接、账号会话和取消登记留给后续 wire job 切片，当前不改变 `account_chat_stream` 路由。

## Alternatives considered

直接在 wire handler 中边读网络边解析会把会话选择、取消线程和 SSE 字节状态揉在一起，难以和 Rust 的分块回放逐项比较。先提取无网络状态的解码器可以用固定合成语料验证边界，再接入后台读取和 job.delta。

## Consequences

Go 账号层有了可独立测试和复用的流式解析边界，后续接入可以复用 `core/netx` 和既有 `BackendClient`。`account_chat_stream` 仍由 Rust 处理，直到会话选择、请求发送和取消登记完成。

## Verification

- `go test ./core/account`
- `go test -race ./core/account`
- `go vet ./core/account`
- `git diff --check`
