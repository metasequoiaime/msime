# Agent Note: 账号打字统计上传编排迁到 Go

Status: implemented

## Problem

`typing_statistics` 已经在 Go 中完成本地状态、节流和上传请求体准备，但 `account` 的 `typing_upload_set` 与 `typing_upload` 仍把同一套编排交给 Rust。账号设置入口因此重复维护开关、节流和远端上传顺序，Go 已有的本地状态能力也无法复用。

## Decision

Go 在目录会话下接管 `typing_upload_set` 和 `typing_upload`。它复用统计模块生成的上传请求体、设备标识和成功记录，并通过 `account.Session` 的实名账号会话调用 `/v1/users/me/typing-statistics` 的 `PUT` 与 `DELETE`。带 `legacy_directory` 的目录请求先安全接管旧会话，再复用同一 Go 路径。打开上传时先确认实名登录，再写本地开关并立即上传；上传失败时保留打开状态。关闭时先写本地关闭状态，再删除云端副本，删除失败时本地开关仍保持关闭。自动上传没有实名登录时只返回本地状态，不发网络请求。`session_store` 请求仍保留 Rust 路径，无网络边界的后续收口见[账号打字统计上传无网络边界迁到 Go](./2026-12-01-account-typing-upload-no-network.md)。

## Alternatives considered

只把 `typing_upload_set` 的本地开关迁到 Go，让远端上传继续回 Rust，会把同一操作拆成两个所有者，无法保证打开即上传和关闭先删除的顺序。一次性复制 Rust 的统计裁剪、账号 HTTP 和本地状态实现则会产生第二套上传协议。复用已有 Go 统计状态，并在账号客户端增加两个窄 HTTP 方法，能保持状态文件和网络边界各自单一，因此采用这一方案。

## Consequences

目录账号会话的打字统计上传、节流、成功记录和关闭删除由 Go 编排，旧目录会话也复用同一 Go 路径，网络失败时错误映射沿用账号客户端的 `account_*` 错误码。本地开关与远端删除的先后关系保持 Rust 语义。移动注入会话仍需后续迁移。

## Verification

账号上传测试覆盖目录会话的登录、未登录、打开、关闭、自动上传、错误顺序和旧目录接管，确认旧目录场景使用 Go 状态与会话路径。
