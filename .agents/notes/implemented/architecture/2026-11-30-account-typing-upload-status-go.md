# Agent Note: 账号打字统计上传状态迁到 Go

Status: implemented

## Problem

`typing_statistics` 已经由 Go 读取和维护本地上传状态，但 `account` 的 `typing_upload_status` 仍把同一份状态连同登录状态交给 Rust。这样设置页通过账号入口读取状态时，仍依赖 Rust 路由，且没有网络或 Rust 时无法使用已有的 Go 本地状态能力。账号上传和删除编排的后续决策见[账号打字统计上传编排迁到 Go](./2026-11-30-account-typing-upload-go.md)，无网络边界的收口见[账号打字统计上传无网络边界迁到 Go](./2026-12-01-account-typing-upload-no-network.md)。

## Decision

Go 接管 `account` 的 `typing_upload_status`，仅接受目录会话和绝对的 `statistics_directory`。处理器复用 `account.Session.Status` 判断实名账号是否登录，并复用 `typingStatisticsReadUploadState` 读取 `typing-statistics-upload.json`，按账号入口既有契约返回 `enabled`、`last_upload_ms` 和 `signed_in`。带 `legacy_directory` 的目录请求先安全接管旧会话，再复用同一 Go 路径。无网络时目录会话也走同一处理器。`typing_upload_set`、`typing_upload` 的账号网络编排另由[账号打字统计上传编排迁到 Go](./2026-11-30-account-typing-upload-go.md)记录，`session_store` 请求仍保留 Rust 路径，无网络请求的边界见[账号打字统计上传无网络边界迁到 Go](./2026-12-01-account-typing-upload-no-network.md)。

## Alternatives considered

一次性把 `typing_upload_set` 和 `typing_upload` 的 HTTP 上传、节流、远端删除一起复制到 Go，可以减少 Rust 路由数量，但会扩大本次切片并重复尚未迁移的账号网络契约。继续让 `typing_upload_status` 走 Rust 则会让已经迁到 Go 的本地状态在账号入口保留不必要的依赖，因此没有采用这两种方案。

## Consequences

账号上传状态页在目录会话下不再依赖 Rust 或 Go 网络服务，旧目录也复用同一 Go 状态读取，登录状态和本地上传状态仍使用各自原有的文件锁与会话读取规则。上传动作、远端删除和移动宿主存储仍由后续迁移处理。测试覆盖未登录、已登录、旧目录、无网络和非法统计目录，并确认非法请求不会触发 Rust。
