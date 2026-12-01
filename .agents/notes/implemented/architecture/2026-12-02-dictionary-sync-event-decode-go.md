# Agent Note: 迁移词库同步事件解码

Status: implemented

## Problem

Go 侧有事件头和 payload 的独立解析，但没有按期望序号、前链头、密钥编号和 AAD 一次完成事件验证与解密的入口。

## Decision

增加 `DecodeEvent`，区分链位置错误、缺少密钥和格式错误，封口事件无需密钥，ops 事件使用 `DataKey` 解密并复用 payload 合规解析。

## Alternatives considered

- **调用方分别执行头解析、链检查和解密。** 容易漏掉认证字段或错误分类，因此没有采用。

## Consequences

远端日志读取可以用单一函数推进链位置和账本 payload，后续 WebDAV pull 只需处理远端文件和状态更新。
