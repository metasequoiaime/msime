# Agent Note: 账号常用语读写迁到 Go

Status: implemented

## Problem

`account` 的 `phrases_load` 和 `phrases_save` 仍通过 Rust 账号编排访问云端常用语，虽然 Go 账号客户端已经具备同一接口的请求、响应校验和会话刷新。

## Decision

Go 在网络可用的目录会话下接管 `phrases_load` 和 `phrases_save`。处理器复用 `account.Session.Phrases` 与 `PutPhrases`，保存请求严格要求非负修订号和存在的常用语数组，条目校验沿用 Go 账号协议。带 `legacy_directory` 的目录请求先安全接管旧会话，再复用同一 Go 路径。注入会话和无网络请求继续走 Rust。

## Alternatives considered

直接在服务层复制常用语 HTTP 请求会绕开已有账号会话刷新和字节限制。只迁移读取而保留保存会让同一页面的冲突与错误语义分裂。复用现有 Go 账号客户端的读写方法能保持请求体和返回值校验一致，因此采用这一方案。

## Consequences

目录账号的常用语页可由 Go 完成云端读写，旧目录会话也复用 Go 账号路径，账号错误码继续由 Go 客户端映射。移动注入存储和无网络路径仍由 Rust 所有。

## Verification

svc 测试覆盖非法保存请求、未登录、无网络回退和旧目录接管后的未登录读写路径，确认非法请求不触发 Rust。
