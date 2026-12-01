# Agent Note: 社区举报的会话存储请求迁到 Go

Status: implemented

## Problem

社区举报的目录模式已经由 Go 账号客户端处理，但移动 `session_store` 请求仍把整个 `community` 操作交给 Rust。举报只需要账号令牌和固定的报告校验，继续保留整条 Rust 网络路径会让同一操作在两种会话来源上分裂。

## Decision

`session_store` 模式的 `report`、作者屏蔽列表、屏蔽和解除屏蔽在 Go 中解析并校验，通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，匿名注册也复用 Go 的会话生命周期，再由 Go 发起对应的社区请求。其他 `session_store` 操作继续保留 Rust，目录模式的既有共享令牌刷新路径不变。

## Alternatives considered

把所有社区操作一起迁到 Go 会把社区皮肤、插件、词包和资源的本地安装事务与会话令牌迁移混在一片，超出举报这条已具备完整 Go HTTP 实现的边界，因此不采用。让 Go 只把举报请求转发回 Rust会保留网络 owner，无法消除本切片的双实现，所以改为只桥接令牌。

## Consequences

移动 Go 设置宿主的举报和作者屏蔽网络请求、会话生命周期和错误映射与桌面统一。其他社区操作和直接调用原生 ABI 的旧宿主行为保持不变。

## Verification

`go test ./core/svc ./core/account`、`go test -race ./core/svc ./core/account`、`go vet ./core/svc ./core/account`、`pnpm run verify-notes` 和 `git diff --check` 作为提交门禁。新增测试使用合成 HTTPS 服务端确认 session store 只调用 `session_store` 原语，不调用 `account_access_token`，也不回退整个 `community` 请求。
