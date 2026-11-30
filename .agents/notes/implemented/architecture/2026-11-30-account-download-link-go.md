# Agent Note: 账号下载链接发送迁到 Go

Status: implemented

## Problem

目录账号的「发送下载链接」操作 `download_link` 仍经 Rust 账号编排执行，尽管 Go 账号客户端已经实现了平台枚举、实名认证、请求体和服务端返回地址校验。

## Decision

Go 在网络可用的目录会话下接管 `download_link`。处理器复用 `account.Session.DownloadLink`，只接受 Rust 协议中的七个平台标识，并将账号客户端的 `account_*` 错误直接映射到宿主响应。带 `legacy_directory` 的目录请求先安全接管旧会话，再复用同一 Go 路径。注入会话和无网络请求继续保留 Rust 路径。

## Alternatives considered

继续让整个操作走 Rust 会保留一条重复的账号 HTTP 实现。直接在服务层拼 HTTP 请求会绕开 Go 账号会话的令牌刷新和返回值校验。复用已有 `Session.DownloadLink` 能保持认证和协议边界一致，因此采用这一方案。

## Consequences

桌面目录账号可以由 Go 完成下载链接邮件请求，未登录时在本地返回 `account_unauthorized`，非法平台不会联网或回退 Rust，旧目录会话也使用 Go 账号路径。移动注入存储和无网络场景仍由 Rust 所有。

## Verification

svc 测试覆盖非法平台、未登录、无网络回退和旧目录接管后的未登录路径，确认非法请求不触发 Rust。
